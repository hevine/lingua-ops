// Package config loads every knob from the environment, validates the whole set
// at boot and fails fast. Nothing else in the process reads os.Getenv.
package config

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/pcxx/lingua-ops/internal/apperr"
)

type Config struct {
	Addr             string
	Env              string
	DataDir          string
	RegistryPath     string
	CORSOrigins      []string
	MetricsInterval  time.Duration
	LogRetentionDays int
	APIToken         string
	AllowSynthetic   bool
	ShutdownGrace    time.Duration
	ReadOnly         bool
	// PoolReadOnly freezes all /api/pool writes without stopping dispatch/usage.
	// APP_READ_ONLY also implies it, so one switch can freeze the whole console.
	PoolReadOnly bool
	// MetricsSource selects the telemetry provider: auto | cadvisor | cgroup | host.
	MetricsSource   string
	CadvisorURL     string
	CadvisorTimeout time.Duration
	// CadvisorMatch maps a service ID onto a cAdvisor container name or label.
	CadvisorMatch map[string]string
	CgroupRoot    string
	// PoolMasterKey seals model-pool API keys (AES-256-GCM). Empty → the pool
	// module generates and keeps one at <DataDir>/pool/.masterkey (0600).
	PoolMasterKey string
	// DeployTargetsPath is the version-controlled list of remote ECS targets.
	DeployTargetsPath string
	// DeploySSHKey is the path to a private key used by the deploy runner. The
	// key material is never read into config and never sent to the browser.
	DeploySSHKey string
	// DeployTimeout bounds a single remote command (scp of .data included).
	DeployTimeout time.Duration
	// DeployDryRun records commands without executing them. Used for rehearsal.
	DeployDryRun bool
}

func Load() (Config, error) {
	match, matchErr := parsePairs(env("APP_CADVISOR_MATCH", ""))
	cfg := Config{
		Addr:              env("APP_ADDR", "127.0.0.1:8787"),
		Env:               env("APP_ENV", "dev"),
		DataDir:           env("APP_DATA_DIR", "./data"),
		RegistryPath:      env("APP_REGISTRY", "./config/registry.json"),
		CORSOrigins:       splitList(env("APP_CORS_ORIGINS", "http://localhost:5173,http://127.0.0.1:5173")),
		MetricsInterval:   envDuration("APP_METRICS_INTERVAL", 5*time.Second),
		LogRetentionDays:  envInt("APP_LOG_RETENTION_DAYS", 7),
		APIToken:          env("APP_API_TOKEN", ""),
		AllowSynthetic:    envBool("APP_ALLOW_SYNTHETIC", true),
		ShutdownGrace:     envDuration("APP_SHUTDOWN_GRACE", 12*time.Second),
		ReadOnly:          envBool("APP_READ_ONLY", false),
		PoolReadOnly:      envBool("POOL_READ_ONLY", false),
		MetricsSource:     strings.ToLower(env("APP_METRICS_SOURCE", "auto")),
		CadvisorURL:       strings.TrimRight(env("APP_CADVISOR_URL", ""), "/"),
		CadvisorTimeout:   envDuration("APP_CADVISOR_TIMEOUT", 2*time.Second),
		CadvisorMatch:     match,
		CgroupRoot:        env("APP_CGROUP_ROOT", "/sys/fs/cgroup"),
		PoolMasterKey:     env("APP_POOL_MASTER_KEY", ""),
		DeployTargetsPath: env("APP_DEPLOY_TARGETS", "./config/deploy-targets.json"),
		DeploySSHKey:      env("APP_DEPLOY_SSH_KEY", ""),
		DeployTimeout:     envDuration("APP_DEPLOY_TIMEOUT", 10*time.Minute),
		DeployDryRun:      envBool("APP_DEPLOY_DRY_RUN", false),
	}

	var problems []string
	if cfg.Addr == "" {
		problems = append(problems, "APP_ADDR 不能为空")
	} else if !isLoopbackAddr(cfg.Addr) {
		// 治理台能下发模型池的明文上游 Key，还对局域网开放就太危险了：
		// 监听 0.0.0.0 / 具体网卡地址时必须显式设置足够长的管理令牌。
		if cfg.APIToken == "" {
			problems = append(problems, "APP_ADDR 监听非回环地址时必须设置 APP_API_TOKEN（否则治理台与模型池对局域网开放）")
		} else if len(cfg.APIToken) < 16 {
			problems = append(problems, "非回环监听时 APP_API_TOKEN 长度不得少于 16 个字符")
		}
	}
	if cfg.MetricsInterval < time.Second {
		problems = append(problems, "APP_METRICS_INTERVAL 不得小于 1s")
	}
	switch cfg.MetricsSource {
	case "auto", "cadvisor", "cgroup", "host":
	default:
		problems = append(problems, "APP_METRICS_SOURCE 仅支持 auto|cadvisor|cgroup|host")
	}
	if cfg.MetricsSource == "cadvisor" && cfg.CadvisorURL == "" {
		problems = append(problems, "APP_METRICS_SOURCE=cadvisor 时必须配置 APP_CADVISOR_URL")
	}
	if cfg.CadvisorURL != "" || cfg.MetricsSource == "cadvisor" {
		if cfg.CadvisorTimeout <= 0 {
			problems = append(problems, "APP_CADVISOR_TIMEOUT 必须大于 0")
		} else if cfg.CadvisorTimeout >= cfg.MetricsInterval/2 {
			problems = append(problems, "APP_CADVISOR_TIMEOUT 必须小于 APP_METRICS_INTERVAL 的一半，避免阻塞采集循环")
		}
	}
	if cfg.CgroupRoot == "" {
		problems = append(problems, "APP_CGROUP_ROOT 不能为空")
	}
	if matchErr != nil {
		problems = append(problems, "APP_CADVISOR_MATCH: "+matchErr.Error())
	}
	if cfg.LogRetentionDays < 1 {
		problems = append(problems, "APP_LOG_RETENTION_DAYS 不得小于 1")
	}
	if cfg.DeployTimeout < 30*time.Second {
		problems = append(problems, "APP_DEPLOY_TIMEOUT 不得小于 30s")
	}
	if cfg.DeployTargetsPath == "" {
		problems = append(problems, "APP_DEPLOY_TARGETS 不能为空")
	}
	if cfg.DeploySSHKey != "" {
		if abs, err := filepath.Abs(cfg.DeploySSHKey); err == nil {
			cfg.DeploySSHKey = abs
		}
	}
	if cfg.Env == "prod" && len(cfg.CORSOrigins) == 0 {
		problems = append(problems, "生产环境必须显式配置 APP_CORS_ORIGINS")
	}
	for _, o := range cfg.CORSOrigins {
		if o == "*" && cfg.Env == "prod" {
			problems = append(problems, "生产环境禁止使用通配符 CORS 来源")
		}
	}
	if abs, err := filepath.Abs(cfg.DataDir); err == nil {
		cfg.DataDir = abs
	}
	if abs, err := filepath.Abs(cfg.RegistryPath); err == nil {
		cfg.RegistryPath = abs
	}
	if err := os.MkdirAll(cfg.DataDir, 0o755); err != nil {
		problems = append(problems, fmt.Sprintf("无法创建数据目录 %s: %v", cfg.DataDir, err))
	}
	if len(problems) > 0 {
		return cfg, apperr.Invalid("config_invalid", "配置校验失败: "+strings.Join(problems, "; "))
	}
	return cfg, nil
}

func env(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	return def
}

func envInt(key string, def int) int {
	if v, ok := os.LookupEnv(key); ok {
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			return n
		}
	}
	return def
}

func envBool(key string, def bool) bool {
	if v, ok := os.LookupEnv(key); ok {
		if b, err := strconv.ParseBool(strings.TrimSpace(v)); err == nil {
			return b
		}
	}
	return def
}

func envDuration(key string, def time.Duration) time.Duration {
	if v, ok := os.LookupEnv(key); ok {
		if d, err := time.ParseDuration(strings.TrimSpace(v)); err == nil {
			return d
		}
	}
	return def
}

// isLoopbackAddr reports whether addr only accepts local connections.
// ":8787" / "0.0.0.0:8787" / "192.168.x.x:8787" are NOT loopback.
func isLoopbackAddr(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// parsePairs reads "svc-id=container-name,other=label" into a lookup table.
func parsePairs(s string) (map[string]string, error) {
	out := map[string]string{}
	for _, pair := range splitList(s) {
		k, v, ok := strings.Cut(pair, "=")
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		if !ok || k == "" || v == "" {
			return nil, fmt.Errorf("无法解析 %q，应为 svc-id=container-name", pair)
		}
		out[k] = v
	}
	return out, nil
}
