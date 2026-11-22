// Package config loads every knob from the environment, validates the whole set
// at boot and fails fast. Nothing else in the process reads os.Getenv.
package config

import (
	"fmt"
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
}

func Load() (Config, error) {
	cfg := Config{
		Addr:             env("APP_ADDR", ":8787"),
		Env:              env("APP_ENV", "dev"),
		DataDir:          env("APP_DATA_DIR", "./data"),
		RegistryPath:     env("APP_REGISTRY", "./config/registry.json"),
		CORSOrigins:      splitList(env("APP_CORS_ORIGINS", "http://localhost:5173,http://127.0.0.1:5173")),
		MetricsInterval:  envDuration("APP_METRICS_INTERVAL", 5*time.Second),
		LogRetentionDays: envInt("APP_LOG_RETENTION_DAYS", 7),
		APIToken:         env("APP_API_TOKEN", ""),
		AllowSynthetic:   envBool("APP_ALLOW_SYNTHETIC", true),
		ShutdownGrace:    envDuration("APP_SHUTDOWN_GRACE", 12*time.Second),
		ReadOnly:         envBool("APP_READ_ONLY", false),
	}

	var problems []string
	if cfg.Addr == "" {
		problems = append(problems, "APP_ADDR 不能为空")
	}
	if cfg.MetricsInterval < time.Second {
		problems = append(problems, "APP_METRICS_INTERVAL 不得小于 1s")
	}
	if cfg.LogRetentionDays < 1 {
		problems = append(problems, "APP_LOG_RETENTION_DAYS 不得小于 1")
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

func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
