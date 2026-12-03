// Package supervisor owns the lifecycle of managed processes: spawn, capture
// output, terminate the whole process group, and report unexpected exits.
package supervisor

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/pcxx/lingua-ops/internal/apperr"
	"github.com/pcxx/lingua-ops/internal/domain"
	"github.com/pcxx/lingua-ops/internal/store"
)

type Sink struct {
	OnLog func(svcID, line string)
	// OnExit receives deliberate=true when the platform itself terminated the
	// process (Stop / Shutdown). A SIGTERM we sent is not a crash and must not
	// raise a critical alert — the caller already records a "stopped" event.
	OnExit func(svc domain.Service, pid int, err error, deliberate bool)
}

type process struct {
	svc       domain.Service
	cmd       *exec.Cmd
	pid       int
	startedAt time.Time
	stopping  bool
	done      chan struct{}
}

type Manager struct {
	store *store.Store
	sink  Sink

	mu    sync.Mutex
	procs map[string]*process
}

func New(st *store.Store, sink Sink) *Manager {
	return &Manager{store: st, sink: sink, procs: map[string]*process{}}
}

// Start launches a managed service. Demo and observed services are rejected
// here on purpose: their lifecycle belongs to another owner.
func (m *Manager) Start(svc domain.Service) (int, error) {
	if svc.Mode != domain.ModeManaged {
		return 0, apperr.Conflict("mode_not_manageable",
			fmt.Sprintf("%s 为 %s 模式，平台不能直接拉起进程", svc.ID, svc.Mode))
	}
	if strings.TrimSpace(svc.Command) == "" {
		return 0, apperr.Invalid("missing_command", "未配置启动命令")
	}
	// Registry entries may be relative so the workspace stays movable; resolve
	// them here, at the point of use, so the file on disk never gets rewritten
	// with machine-specific absolute paths.
	cwd := m.store.ResolvePath(svc.Cwd)
	if cwd != "" {
		if st, err := os.Stat(cwd); err != nil || !st.IsDir() {
			return 0, apperr.Invalid("cwd_missing", "工作目录不存在: "+svc.Cwd+" (解析为 "+cwd+")")
		}
	}

	m.mu.Lock()
	if p, ok := m.procs[svc.ID]; ok && p.cmd.Process != nil {
		m.mu.Unlock()
		return p.pid, apperr.Conflict("already_running", svc.ID+" 已在运行")
	}
	m.mu.Unlock()

	args := svc.Args
	var cmd *exec.Cmd
	if len(args) == 0 && strings.ContainsAny(svc.Command, " \t") {
		cmd = exec.Command("/bin/sh", "-c", svc.Command)
	} else {
		cmd = exec.Command(m.store.ResolveCommand(svc.Command, cwd), args...)
	}
	cmd.Dir = cwd
	cmd.Env = os.Environ()
	for k, v := range svc.Env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	// Own process group so a stop kills children too (uvicorn reload, node
	// workers, etc.) instead of orphaning them.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return 0, apperr.Wrap("spawn_failed", "无法接管标准输出", err)
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return 0, apperr.Wrap("spawn_failed", "无法接管标准错误", err)
	}

	if err := cmd.Start(); err != nil {
		return 0, apperr.Wrap("spawn_failed", "启动失败: "+svc.Command, err)
	}

	p := &process{svc: svc, cmd: cmd, pid: cmd.Process.Pid, startedAt: time.Now(), done: make(chan struct{})}
	m.mu.Lock()
	m.procs[svc.ID] = p
	m.mu.Unlock()

	go m.pump(svc.ID, stdout, "OUT")
	go m.pump(svc.ID, stderr, "ERR")
	go m.wait(p)

	m.store.AppendLog(svc.ID, fmt.Sprintf("INFO  [supervisor] process started pid=%d cmd=%q", p.pid, svc.Command))
	return p.pid, nil
}

func (m *Manager) pump(svcID string, r io.Reader, tag string) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	for sc.Scan() {
		line := sc.Text()
		m.store.AppendLog(svcID, tag+" "+line)
		if m.sink.OnLog != nil {
			m.sink.OnLog(svcID, line)
		}
	}
}

func (m *Manager) wait(p *process) {
	err := p.cmd.Wait()
	close(p.done)

	m.mu.Lock()
	stopping := p.stopping
	delete(m.procs, p.svc.ID)
	m.mu.Unlock()

	m.store.AppendLog(p.svc.ID, fmt.Sprintf("INFO  [supervisor] process exited pid=%d stopping=%v err=%v", p.pid, stopping, err))
	if m.sink.OnExit != nil {
		m.sink.OnExit(p.svc, p.pid, err, stopping)
	}
}

// Stop sends SIGTERM to the process group, escalating to SIGKILL after grace.
func (m *Manager) Stop(id string, grace time.Duration) error {
	m.mu.Lock()
	p, ok := m.procs[id]
	if ok {
		p.stopping = true
	}
	m.mu.Unlock()
	if !ok {
		return apperr.Conflict("not_running", id+" 当前没有由平台托管的进程")
	}

	if err := syscall.Kill(-p.pid, syscall.SIGTERM); err != nil {
		_ = p.cmd.Process.Signal(syscall.SIGTERM)
	}

	select {
	case <-p.done:
		return nil
	case <-time.After(grace):
	}

	if err := syscall.Kill(-p.pid, syscall.SIGKILL); err != nil {
		_ = p.cmd.Process.Kill()
	}
	select {
	case <-p.done:
	case <-time.After(5 * time.Second):
		return apperr.Internal("kill_timeout", "进程未在预期时间内退出: "+id)
	}
	return nil
}

// Running returns the pid of a supervised process, if any.
func (m *Manager) Running(id string) (int, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.procs[id]
	if !ok || p.cmd.Process == nil {
		return 0, false
	}
	return p.pid, true
}

func (m *Manager) StartedAt(id string) (time.Time, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if p, ok := m.procs[id]; ok {
		return p.startedAt, true
	}
	return time.Time{}, false
}

// Shutdown terminates every supervised process; used by graceful shutdown.
func (m *Manager) Shutdown(grace time.Duration) {
	m.mu.Lock()
	ids := make([]string, 0, len(m.procs))
	for id := range m.procs {
		ids = append(ids, id)
	}
	m.mu.Unlock()
	for _, id := range ids {
		_ = m.Stop(id, grace)
	}
}

// Alive reports whether a pid exists (used in observed mode).
func Alive(pid int) bool {
	if pid <= 0 {
		return false
	}
	return syscall.Kill(pid, 0) == nil
}

var _ = context.Background
