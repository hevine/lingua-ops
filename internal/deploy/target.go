// Package deploy is the remote execution layer for 一键上线. It deliberately
// shells out to ssh/scp/rsync instead of adding a Go dependency, keeping the
// console's "standard library only" promise. Every operator-controlled value
// is validated here before it can reach a command line.
package deploy

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"regexp"
	"strings"

	"github.com/pcxx/lingua-ops/internal/apperr"
	"github.com/pcxx/lingua-ops/internal/domain"
)

var (
	reID   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)
	reUser = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_-]{0,31}$`)
	reHost = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.-]{0,252}$`)
	// Paths may be absolute or relative, but no shell metacharacters or spaces.
	rePath = regexp.MustCompile(`^[A-Za-z0-9_./@+=-]+$`)
)

type targetFile struct {
	Version int                   `json:"version"`
	Targets []domain.DeployTarget `json:"targets"`
}

// LoadTargets reads the version-controlled target list. A missing file is a
// normal state: the console still runs, only the deploy page is empty.
func LoadTargets(path string) ([]domain.DeployTarget, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []domain.DeployTarget{}, nil
		}
		return nil, apperr.Wrap("deploy_targets_read", "无法读取部署目标清单", err)
	}
	var file targetFile
	if err := json.Unmarshal(raw, &file); err != nil {
		return nil, apperr.Invalid("deploy_targets_parse", "部署目标清单不是合法 JSON: "+err.Error())
	}
	out := make([]domain.DeployTarget, 0, len(file.Targets))
	for _, t := range file.Targets {
		if err := ValidateTarget(t); err != nil {
			return nil, apperr.Invalid("deploy_target_invalid", fmt.Sprintf("目标 %s: %v", t.ID, err))
		}
		out = append(out, normalizeTarget(t))
	}
	return out, nil
}

// ValidateTarget is a security boundary: nothing from the target file reaches
// exec.Command until it passes this function.
func ValidateTarget(t domain.DeployTarget) error {
	if !reID.MatchString(t.ID) {
		return fmt.Errorf("id 只能包含字母数字、- 和 _，且不超过 64 字符")
	}
	if strings.TrimSpace(t.Name) == "" {
		return fmt.Errorf("name 必填")
	}
	if !reHost.MatchString(t.Host) || strings.Contains(t.Host, "..") {
		return fmt.Errorf("host 不是合法的 IP 或域名")
	}
	if t.User != "" && !reUser.MatchString(t.User) {
		return fmt.Errorf("user 含非法字符")
	}
	if t.AppUser != "" && !reUser.MatchString(t.AppUser) {
		return fmt.Errorf("appUser 含非法字符")
	}
	if t.Port < 0 || t.Port > 65535 {
		return fmt.Errorf("port 必须在 1-65535")
	}
	if t.AppDir != "" && (!strings.HasPrefix(t.AppDir, "/") || !rePath.MatchString(t.AppDir)) {
		return fmt.Errorf("appDir 必须是绝对路径且不含空格或 shell 元字符")
	}
	if t.RepoURL != "" {
		if !strings.HasPrefix(t.RepoURL, "https://") || strings.ContainsAny(t.RepoURL, " \t\r\n;|&$`") {
			return fmt.Errorf("repoUrl 必须是 https 且不含特殊字符")
		}
	}
	if t.Branch != "" && !reID.MatchString(t.Branch) {
		return fmt.Errorf("branch 含非法字符")
	}
	if t.Domain != "" && !reHost.MatchString(t.Domain) {
		return fmt.Errorf("domain 不是合法域名")
	}
	if t.Email != "" && (strings.ContainsAny(t.Email, " \t\r\n;|&$`") || !strings.Contains(t.Email, "@")) {
		return fmt.Errorf("email 格式不合法")
	}
	if t.SSHKey != "" && !rePath.MatchString(t.SSHKey) {
		return fmt.Errorf("sshKey 路径含非法字符")
	}
	for label, p := range map[string]string{
		"repoDir": t.Sources.RepoDir,
		"sdkRoot": t.Sources.SDKRoot,
		"dataDir": t.Sources.DataDir,
		"envFile": t.Sources.EnvFile,
	} {
		if p != "" && !rePath.MatchString(p) {
			return fmt.Errorf("sources.%s 路径含非法字符", label)
		}
	}
	if t.Scope.Code && t.Sources.RepoDir == "" && t.RepoURL == "" {
		return fmt.Errorf("启用 code 时必须提供 sources.repoDir 或 repoUrl")
	}
	if t.Scope.SDK && (t.Sources.SDKRoot == "" || t.AppDir == "") {
		return fmt.Errorf("启用 sdk 时必须提供 sources.sdkRoot 与 appDir")
	}
	if t.Scope.Data && (t.Sources.DataDir == "" || t.AppDir == "") {
		return fmt.Errorf("启用 data 时必须提供 sources.dataDir 与 appDir")
	}
	if t.Scope.Env && (t.Sources.EnvFile == "" || t.AppDir == "") {
		return fmt.Errorf("启用 env 时必须提供 sources.envFile 与 appDir")
	}
	return nil
}

func normalizeTarget(t domain.DeployTarget) domain.DeployTarget {
	if t.User == "" {
		t.User = "root"
	}
	if t.AppUser == "" {
		t.AppUser = "waiyu"
	}
	if t.Port == 0 {
		t.Port = 22
	}
	if t.AppDir == "" {
		t.AppDir = "/opt/waiyu-baodian"
	}
	if t.Branch == "" {
		t.Branch = "main"
	}
	return t
}

// ResolveKey picks the target-specific key first, then the global one.
func ResolveKey(t domain.DeployTarget, global string) string {
	if t.SSHKey != "" {
		return t.SSHKey
	}
	return global
}

// HostKey is useful for audit messages without exposing credentials.
func HostKey(t domain.DeployTarget) string {
	return fmt.Sprintf("%s@%s:%d", t.User, t.Host, t.Port)
}

// IsIP reports whether the host is a literal address (used to skip TLS).
func IsIP(host string) bool {
	return net.ParseIP(host) != nil
}
