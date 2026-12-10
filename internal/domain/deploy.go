package domain

import "time"

// DeployScope is the four-piece payload of a full 外语宝典 deployment. Each
// flag is independent so routine updates can ship code only while the first
// run still carries data and secrets.
type DeployScope struct {
	Code bool `json:"code"`
	SDK  bool `json:"sdk"`
	Data bool `json:"data"`
	Env  bool `json:"env"`
}

// DeploySources points at the local copies that a deploy job uploads. Paths are
//绝对 or relative to the console's working directory; nothing here is sent to
// the browser beyond the target metadata.
type DeploySources struct {
	RepoDir  string `json:"repoDir"`            // 主仓库本地路径
	SDKRoot  string `json:"sdkRoot"`            // 三个 SDK 的父目录（同级）
	DataDir  string `json:"dataDir"`            // 本地 .data
	EnvFile  string `json:"envFile"`            // 本地 .env（生产配置）
}

// DeployTarget is one remote ECS host. It is version-controlled in
// config/deploy-targets.json; the SSH key itself never lives in this file.
type DeployTarget struct {
	ID          string        `json:"id"`
	Name        string        `json:"name"`
	Description string        `json:"description,omitempty"`
	Host        string        `json:"host"`               // 公网 IP 或域名
	User        string        `json:"user"`               // SSH 用户，默认 root
	// AppUser is the OS user that runs the service (waiyu in the guide). Data
	// files are chowned to it so the systemd unit can write the SQLite db.
	AppUser     string        `json:"appUser"`            // 默认 waiyu
	Port        int           `json:"port"`               // 默认 22
	AppDir      string        `json:"appDir"`             // 默认 /opt/waiyu-baodian
	RepoURL     string        `json:"repoUrl"`            // 首次克隆用；为空则用本地打包上传
	Branch      string        `json:"branch"`             // 默认 main
	Domain      string        `json:"domain,omitempty"`   // Nginx server_name
	Email       string        `json:"email,omitempty"`    // certbot 邮箱；为空跳过证书
	EnableTLS   bool          `json:"enableTls"`
	Scope       DeployScope   `json:"scope"`
	Sources     DeploySources `json:"sources"`
	// SSHKey overrides APP_DEPLOY_SSH_KEY for this target. Still a path, never
	// the key material itself.
	SSHKey string `json:"sshKey,omitempty"`
}

// DeployStep is one stage of a real deployment. Output is the tail of the
// combined command output, truncated by the runner before persistence.
type DeployStep struct {
	Key        string     `json:"key"`
	Label      string     `json:"label"`
	Status     string     `json:"status"` // pending | running | success | failed | skipped
	Detail     string     `json:"detail,omitempty"`
	Output     string     `json:"output,omitempty"`
	StartedAt  *time.Time `json:"startedAt,omitempty"`
	FinishedAt *time.Time `json:"finishedAt,omitempty"`
	DurationMs int64      `json:"durationMs"`
}

// DeployJob is one deployment attempt against a target.
type DeployJob struct {
	ID         string       `json:"id"`
	TargetID   string       `json:"targetId"`
	TargetName string       `json:"targetName"`
	Version    string       `json:"version"`
	Scope      DeployScope  `json:"scope"`
	DryRun     bool         `json:"dryRun,omitempty"`
	Status     string       `json:"status"` // queued | running | succeeded | failed
	Author     string       `json:"author"`
	Note       string       `json:"note,omitempty"`
	Steps      []DeployStep `json:"steps"`
	StartedAt  time.Time    `json:"startedAt"`
	FinishedAt *time.Time   `json:"finishedAt,omitempty"`
}
