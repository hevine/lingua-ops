package deploy

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/pcxx/lingua-ops/internal/config"
	"github.com/pcxx/lingua-ops/internal/domain"
)

const maxOutput = 4000

var sdkModules = []struct{ dir, entry string }{
	{"explain-video-sdk", "explain-video.cjs"},
	{"hevc-player-sdk", "hevc-player.cjs"},
	{"ui-kit-sdk", "ui-kit.cjs"},
}

var reNodeVersion = regexp.MustCompile(`v(\d+)`)

type command struct {
	name  string
	args  []string
	note  string
	local bool // true = run on the console host, false = via ssh
}

// Runner executes one deployment stage at a time. execFn is injectable so the
// whole flow can be rehearsed in a unit test without touching a real server.
type Runner struct {
	cfg    config.Config
	execFn func(ctx context.Context, name string, args ...string) ([]byte, error)
}

func New(cfg config.Config) *Runner {
	return &Runner{cfg: cfg, execFn: defaultExec}
}

func defaultExec(ctx context.Context, name string, args ...string) ([]byte, error) {
	return exec.CommandContext(ctx, name, args...).CombinedOutput()
}

// PlannedSteps mirrors the scope: skipped stages are still shown in the UI so
// the operator can see exactly what was and was not shipped.
func PlannedSteps(scope domain.DeployScope) []domain.DeployStep {
	steps := []domain.DeployStep{
		{Key: "preflight", Label: "环境预检", Status: "pending"},
		{Key: "bootstrap-env", Label: "服务器环境准备", Status: "pending"},
	}
	if scope.SDK {
		steps = append(steps, domain.DeployStep{Key: "sdk", Label: "SDK 传输与构建", Status: "pending"})
	}
	if scope.Code {
		steps = append(steps, domain.DeployStep{Key: "code", Label: "代码同步", Status: "pending"})
	}
	if scope.Env {
		steps = append(steps, domain.DeployStep{Key: "env", Label: "生产配置下发", Status: "pending"})
	}
	if scope.Data {
		steps = append(steps, domain.DeployStep{Key: "data", Label: "数据快照与迁移", Status: "pending"})
	}
	steps = append(steps, domain.DeployStep{Key: "bootstrap", Label: "依赖构建与服务重启", Status: "pending"})
	steps = append(steps, domain.DeployStep{Key: "verify", Label: "健康检查", Status: "pending"})
	return steps
}

// RunStage executes one stage and returns a short summary plus the tail of all
// command output. An error short-circuits the remaining commands in that stage.
func (r *Runner) RunStage(ctx context.Context, key string, t domain.DeployTarget, job domain.DeployJob) (string, string, error) {
	cmds, err := r.commandsFor(key, t, job)
	if err != nil {
		return "", "", err
	}
	var out strings.Builder
	for _, c := range cmds {
		if r.cfg.DeployDryRun {
			out.WriteString("DRY-RUN: " + c.name + " " + strings.Join(c.args, " ") + "\n")
			continue
		}
		stepCtx, cancel := context.WithTimeout(ctx, r.cfg.DeployTimeout)
		raw, runErr := r.execFn(stepCtx, c.name, c.args...)
		cancel()
		if len(raw) > 0 {
			out.WriteString(tail(string(raw), maxOutput))
			out.WriteByte('\n')
		}
		if runErr != nil {
			return c.note, tail(out.String(), maxOutput), fmt.Errorf("%s 失败: %w", c.note, runErr)
		}
	}
	return stageLabel(key), tail(out.String(), maxOutput), nil
}

func stageLabel(key string) string {
	for _, s := range PlannedSteps(domain.DeployScope{Code: true, SDK: true, Data: true, Env: true}) {
		if s.Key == key {
			return s.Label
		}
	}
	return key
}

// commandsFor builds the exact command list. Every interpolated value comes
// from a ValidateTarget-approved target or a fixed constant.
func (r *Runner) commandsFor(key string, t domain.DeployTarget, job domain.DeployJob) ([]command, error) {
	keyPath := ResolveKey(t, r.cfg.DeploySSHKey)
	remote := func(script string, note string) command {
		return command{name: "ssh", args: r.sshArgs(t, keyPath, script), note: note}
	}
	app := t.AppDir

	switch key {
	case "preflight":
		// Rehearsal skips local filesystem checks so it can run anywhere.
		if !r.cfg.DeployDryRun {
			if keyPath != "" {
				info, err := os.Stat(keyPath)
				if err != nil {
					return nil, fmt.Errorf("SSH 私钥不可读: %w", err)
				}
				if info.Mode().Perm()&0o077 != 0 {
					return nil, fmt.Errorf("SSH 私钥权限过宽，请 chmod 600 %s", keyPath)
				}
			}
			if job.Scope.Code && t.Sources.RepoDir != "" {
				if err := requireDir(t.Sources.RepoDir, "主仓库"); err != nil {
					return nil, err
				}
			}
			if job.Scope.SDK {
				if err := requireDir(t.Sources.SDKRoot, "SDK 根目录"); err != nil {
					return nil, err
				}
			}
			if job.Scope.Data {
				if err := requireDir(t.Sources.DataDir, "数据目录"); err != nil {
					return nil, err
				}
			}
			if job.Scope.Env {
				if err := requireFile(t.Sources.EnvFile, "生产配置"); err != nil {
					return nil, err
				}
			}
		}
		// Preflight only proves reachability and capacity. Node/user/dir are
		// prepared by the next stage, so a virgin ECS must not fail here.
		return []command{
			remote(fmt.Sprintf(
				"echo __OK__ && uname -sr && df -h %s", parentOf(app)),
				"SSH 连通与磁盘检查"),
		}, nil

	case "bootstrap-env":
		// A fresh ECS has no Node, no app user and no app directory. Bootstrap
		// the runtime here so the later sdk/code/data stages can run. All steps
		// are idempotent; values are ValidateTarget-approved.
		script := strings.Join([]string{
			"set -e",
			"if ! command -v node >/dev/null 2>&1 || [ \"$(node -p 'process.versions.node.split(\".\")[0]' 2>/dev/null || echo 0)\" -lt 24 ]; then",
			"  curl -fsSL https://deb.nodesource.com/setup_24.x | bash -",
			"  apt-get install -y nodejs",
			"fi",
			fmt.Sprintf("id -u %s >/dev/null 2>&1 || useradd -m -s /bin/bash %s", t.AppUser, t.AppUser),
			fmt.Sprintf("mkdir -p %s", app),
			fmt.Sprintf("chown -R %s:%s %s", t.AppUser, t.AppUser, app),
			"printf 'node=' && node -v && printf 'npm=' && npm -v && id -u " + t.AppUser,
		}, "\n")
		return []command{remote(script, "安装 Node 24 / 建应用用户与目录")}, nil

	case "sdk":
		cmds := make([]command, 0, len(sdkModules)*3)
		for _, mod := range sdkModules {
			src := filepath.Join(t.Sources.SDKRoot, mod.dir)
			dst := fmt.Sprintf("%s@%s:%s/%s/", t.User, t.Host, parentOf(app), mod.dir)
			cmds = append(cmds, command{
				name: "rsync", args: r.rsyncArgs(t, keyPath, src+"/", dst, ".git", "node_modules"),
				note: mod.dir + " 传输",
			})
			cmds = append(cmds, remote(fmt.Sprintf(
				"cd %s/%s && npm ci && npm run build", parentOf(app), mod.dir), mod.dir+" 构建"))
			// The teaching's #1 pitfall: dist/*.cjs must exist after build.
			cmds = append(cmds, remote(fmt.Sprintf(
				"test -f %s/%s/dist/%s", parentOf(app), mod.dir, mod.entry), mod.dir+" 产物校验"))
		}
		return cmds, nil

	case "code":
		if t.RepoURL != "" {
			// bootstrap-env chowns appDir to the service user; root's git then
			// refuses the repo as "dubious ownership" on idempotent re-runs.
			script := fmt.Sprintf(
				"git config --global --add safe.directory %s && if [ -d %s/.git ]; then cd %s && git fetch origin %s && git checkout %s && git pull --ff-only origin %s; else git clone -b %s %s %s; fi",
				app, app, app, t.Branch, t.Branch, t.Branch, t.Branch, t.RepoURL, app)
			return []command{remote(script, "git 同步代码")}, nil
		}
		src := t.Sources.RepoDir + "/"
		dst := fmt.Sprintf("%s@%s:%s/", t.User, t.Host, app)
		return []command{command{
			name: "rsync", args: r.rsyncArgs(t, keyPath, src, dst,
				".git", "node_modules", ".data", ".voice-venv", "dist", "local-asr/.venv", "local-asr/models"),
			note: "本地代码打包同步",
		}, remote(fmt.Sprintf(
			"cd %s && git rev-parse --is-inside-work-tree >/dev/null 2>&1 || (git init -b %s && git add . && git commit -m 'initial import')",
			app, t.Branch), "初始化远端仓库")}, nil

	case "env":
		dst := fmt.Sprintf("%s@%s:%s/.env", t.User, t.Host, app)
		return []command{
			{name: "scp", args: r.scpArgs(t, keyPath, t.Sources.EnvFile, dst), note: "下发 .env"},
			remote(fmt.Sprintf("chmod 600 %s/.env", app), "收紧 .env 权限"),
		}, nil

	case "data":
		snapshot := r.snapshotPath()
		dstDir := fmt.Sprintf("%s@%s:%s/.data/", t.User, t.Host, app)
		return []command{
			{
				name: "sqlite3",
				args: []string{filepath.Join(t.Sources.DataDir, "app.db"), ".backup " + snapshot},
				note: "SQLite 在线一致性快照（含 WAL）",
			},
			command{
				name: "rsync", args: r.rsyncArgs(t, keyPath, t.Sources.DataDir+"/", dstDir,
					"app.db", "app.db-*", "backups", "cdp-profile"),
				note: "数据目录同步（排除 db 与历史备份）",
			},
			{name: "scp", args: r.scpArgs(t, keyPath, snapshot,
				fmt.Sprintf("%s@%s:%s/.data/app.db", t.User, t.Host, app)), note: "SQLite 一致性快照"},
			remote(fmt.Sprintf(
				"chown -R %s:%s %s/.data && chmod 700 %s/.data && chmod 600 %s/.data/.authkey %s/.data/.llmkey 2>/dev/null || true",
				t.AppUser, t.AppUser, app, app, app, app), "修复数据目录权限"),
		}, nil

	case "bootstrap":
		// Full runs use the repo's own idempotent bootstrap; code-only runs use
		// deploy.sh. Reusing the scripts keeps one source of truth with the guide.
		if job.Scope.SDK || job.Scope.Data || job.Scope.Env {
			tls := "0"
			if t.EnableTLS && t.Domain != "" {
				tls = "1"
			}
			// The GitHub repo ships a trimmed deploy/ (deploy.sh + nginx.conf +
			// service) but NOT bootstrap-aliyun-hk.sh. Re-sync the deploy assets
			// from the local repo so a fresh clone can actually bootstrap.
			var cmds []command
			if t.Sources.RepoDir != "" {
				for _, asset := range []string{"bootstrap-aliyun-hk.sh", "deploy.sh", "nginx.conf", "waiyu-baodian.service"} {
					src := filepath.Join(t.Sources.RepoDir, "deploy", asset)
					dst := fmt.Sprintf("%s@%s:%s/deploy/%s", t.User, t.Host, app, asset)
					cmds = append(cmds, command{
						name: "scp", args: r.scpArgs(t, keyPath, src, dst), note: "同步部署脚本 " + asset,
					})
				}
				cmds = append(cmds, remote(fmt.Sprintf(
					"chmod +x %s/deploy/*.sh", app), "赋予部署脚本执行权限"))
			}
			script := fmt.Sprintf("cd %s && sudo DOMAIN=%s EMAIL=%s ENABLE_TLS=%s bash deploy/bootstrap-aliyun-hk.sh",
				app, defaultIfEmpty(t.Domain, t.Host), t.Email, tls)
			cmds = append(cmds, remote(script, "执行 bootstrap 全量部署"))
			return cmds, nil
		}
		return []command{remote(fmt.Sprintf(
			"cd %s && sudo -u %s ./deploy/deploy.sh", app, t.User), "执行日常更新脚本")}, nil

	case "verify":
		return []command{
			remote(fmt.Sprintf("curl -fsS --max-time 10 http://127.0.0.1:4399/api/ready"), "本地健康探针"),
		}, nil
	}
	return nil, fmt.Errorf("未知部署阶段: %s", key)
}

func (r *Runner) sshArgs(t domain.DeployTarget, keyPath string, script string) []string {
	args := []string{"-o", "BatchMode=yes", "-o", "StrictHostKeyChecking=accept-new", "-o", "ConnectTimeout=10"}
	if keyPath != "" {
		args = append(args, "-i", keyPath)
	}
	args = append(args, "-p", strconv.Itoa(t.Port), fmt.Sprintf("%s@%s", t.User, t.Host), script)
	return args
}

func (r *Runner) scpArgs(t domain.DeployTarget, keyPath, src, dst string) []string {
	args := []string{"-o", "BatchMode=yes", "-o", "StrictHostKeyChecking=accept-new"}
	if keyPath != "" {
		args = append(args, "-i", keyPath)
	}
	args = append(args, "-P", strconv.Itoa(t.Port), src, dst)
	return args
}

func (r *Runner) rsyncArgs(t domain.DeployTarget, keyPath, src, dst string, excludes ...string) []string {
	transport := fmt.Sprintf("ssh -o StrictHostKeyChecking=accept-new -p %d", t.Port)
	if keyPath != "" {
		transport += " -i " + keyPath
	}
	// --info=progress2 is rsync 3.x only; macOS ships rsync 2.6.9. Use -v so
	// the console host and Linux servers share one compatible flag set.
	args := []string{"-az", "-v", "-e", transport}
	for _, ex := range excludes {
		args = append(args, "--exclude", ex)
	}
	return append(args, src, dst)
}

// snapshotPath is unique per run so a rehearsal cannot overwrite a real backup.
// Copying app.db alone would lose the WAL observed on the live local service.
func (r *Runner) snapshotPath() string {
	return filepath.Join(os.TempDir(), fmt.Sprintf("waiyu-snapshot-%d.db", time.Now().UnixNano()))
}

func requireDir(p, label string) error {
	info, err := os.Stat(p)
	if err != nil {
		return fmt.Errorf("%s目录不可读 %s: %w", label, p, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("%s不是目录: %s", label, p)
	}
	return nil
}

func requireFile(p, label string) error {
	info, err := os.Stat(p)
	if err != nil {
		return fmt.Errorf("%s文件不可读 %s: %w", label, p, err)
	}
	if info.IsDir() {
		return fmt.Errorf("%s不是文件: %s", label, p)
	}
	return nil
}

func parentOf(appDir string) string { return filepath.Dir(appDir) }

func defaultIfEmpty(v, def string) string {
	if strings.TrimSpace(v) == "" {
		return def
	}
	return v
}

func tail(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	return "...(输出已截断)...\n" + s[len(s)-n:]
}

// ParseNodeMajor is used by preflight callers to enforce the Node >= 24 rule.
func ParseNodeMajor(output string) int {
	if m := reNodeVersion.FindStringSubmatch(output); len(m) == 2 {
		if n, err := strconv.Atoi(m[1]); err == nil {
			return n
		}
	}
	return 0
}

// StageTimeout is exposed for docs/tests that need the configured bound.
func (r *Runner) StageTimeout() time.Duration { return r.cfg.DeployTimeout }
