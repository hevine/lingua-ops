// Package domain holds the shared vocabulary of the console: services, runtime
// samples, alerts, events, releases. It has no dependencies on storage, HTTP or
// process management so every layer can speak the same types.
package domain

import "time"

// Kind classifies a managed workload. The console groups services by kind on the
// dashboard and colours them in the topology graph.
type Kind string

const (
	KindEdge    Kind = "edge"    // nginx / gateway entry
	KindBackend Kind = "backend" // business API services
	KindModel   Kind = "model"   // LLM / translation / TTS inference
	KindASR     Kind = "asr"     // speech recognition & pronunciation scoring
	KindStorage Kind = "storage" // postgres / redis / object storage
	KindWorker  Kind = "worker"  // async consumers, cron jobs
)

// Mode declares how the console relates to the process.
type Mode string

const (
	// ModeManaged  the console spawns and supervises the process itself.
	ModeManaged Mode = "managed"
	// ModeObserved the process runs elsewhere; the console only samples its PID,
	// port health and log file.
	ModeObserved Mode = "observed"
	// ModeDemo is a fully simulated service. Used for the seeded blueprint of
	// 外语学习宝典 so the console is explorable before real services are wired up.
	ModeDemo Mode = "demo"
)

// Status is the lifecycle state of a service.
type Status string

const (
	StatusRunning  Status = "running"
	StatusStarting Status = "starting"
	StatusStopping Status = "stopping"
	StatusStopped  Status = "stopped"
	StatusDegraded Status = "degraded"
	StatusCrashed  Status = "crashed"
	StatusUnknown  Status = "unknown"
)

// Service is the static definition of a workload: where its code lives, how it
// starts, what it depends on.
type Service struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Kind        Kind              `json:"kind"`
	Group       string            `json:"group"`
	Description string            `json:"description"`
	Owner       string            `json:"owner"`
	Tier        int               `json:"tier"`
	Mode        Mode              `json:"mode"`
	Cwd         string            `json:"cwd"`
	Command     string            `json:"command,omitempty"`
	Args        []string          `json:"args,omitempty"`
	Env         map[string]string `json:"env,omitempty"`
	Port        int               `json:"port,omitempty"`
	HealthPath  string            `json:"healthPath,omitempty"`
	PID         int               `json:"pid,omitempty"`
	LogPath     string            `json:"logPath,omitempty"`
	RepoURL     string            `json:"repoUrl,omitempty"`
	Branch      string            `json:"branch,omitempty"`
	Version     string            `json:"version"`
	PrevVersion string            `json:"prevVersion,omitempty"`
	DependsOn   []string          `json:"dependsOn"`
	Tags        []string          `json:"tags,omitempty"`
	AutoStart   bool              `json:"autoStart"`
	CreatedAt   time.Time         `json:"createdAt"`
	UpdatedAt   time.Time         `json:"updatedAt"`
}

// Health is the result of the last active probe (or simulated probe).
type Health struct {
	State     string    `json:"state"` // ok | fail | unknown
	Message   string    `json:"message,omitempty"`
	LatencyMs int       `json:"latencyMs,omitempty"`
	CheckedAt time.Time `json:"checkedAt"`
}

// Runtime is the live view of a service, refreshed every collector tick.
type Runtime struct {
	ServiceID  string     `json:"serviceId"`
	Status     Status     `json:"status"`
	PID        int        `json:"pid"`
	StartedAt  *time.Time `json:"startedAt,omitempty"`
	UptimeSec  int64      `json:"uptimeSec"`
	CPU        float64    `json:"cpu"`
	MemBytes   int64      `json:"memBytes"`
	MemPercent float64    `json:"memPercent"`
	Threads    int        `json:"threads"`
	Restarts   int        `json:"restarts"`
	Health     Health     `json:"health"`
	DataSource string     `json:"dataSource"` // process | probe | sim
	LastError  string     `json:"lastError,omitempty"`
	UpdatedAt  time.Time  `json:"updatedAt"`
}

// ServiceView is the API shape: static definition + live runtime + topology hints.
type ServiceView struct {
	Service
	Runtime    Runtime  `json:"runtime"`
	Dependents []string `json:"dependents"`
}

// MetricSample is one point in a service time series.
type MetricSample struct {
	T         int64   `json:"t"` // unix milliseconds
	CPU       float64 `json:"cpu"`
	Mem       int64   `json:"mem"`
	MemPct    float64 `json:"memPct"`
	Threads   int     `json:"threads"`
	LatencyMs int     `json:"latencyMs,omitempty"`
	Status    Status  `json:"status"`
}

// Severity levels for alerts and events.
const (
	SeverityCritical = "critical"
	SeverityWarning  = "warning"
	SeverityInfo     = "info"
)

// Alert is an active anomaly on a service.
type Alert struct {
	ID          string    `json:"id"`
	ServiceID   string    `json:"serviceId"`
	ServiceName string    `json:"serviceName"`
	Rule        string    `json:"rule"`
	Severity    string    `json:"severity"`
	Title       string    `json:"title"`
	Detail      string    `json:"detail"`
	StartedAt   time.Time `json:"startedAt"`
}

// Event is an immutable audit entry.
type Event struct {
	ID          string         `json:"id"`
	ServiceID   string         `json:"serviceId,omitempty"`
	ServiceName string         `json:"serviceName,omitempty"`
	Type        string         `json:"type"` // service.start, service.crash, release.deploy, ...
	Severity    string         `json:"severity"`
	Message     string         `json:"message"`
	At          time.Time      `json:"at"`
	Meta        map[string]any `json:"meta,omitempty"`
}

// Release is one pass through the delivery pipeline.
type Release struct {
	ID          string        `json:"id"`
	ServiceID   string        `json:"serviceId"`
	ServiceName string        `json:"serviceName"`
	Version     string        `json:"version"`
	PrevVersion string        `json:"prevVersion,omitempty"`
	Env         string        `json:"env"`
	Status      string        `json:"status"` // queued | running | succeeded | failed | rolled_back
	Commit      string        `json:"commit"`
	Author      string        `json:"author"`
	Note        string        `json:"note,omitempty"`
	StartedAt   time.Time     `json:"startedAt"`
	FinishedAt  *time.Time    `json:"finishedAt,omitempty"`
	Steps       []ReleaseStep `json:"steps"`
}

// ReleaseStep is one stage of the pipeline.
type ReleaseStep struct {
	Key        string     `json:"key"`
	Label      string     `json:"label"`
	Status     string     `json:"status"` // pending | running | success | failed | skipped
	Detail     string     `json:"detail,omitempty"`
	StartedAt  *time.Time `json:"startedAt,omitempty"`
	FinishedAt *time.Time `json:"finishedAt,omitempty"`
	DurationMs int64      `json:"durationMs"`
}

// GraphNode / GraphEdge power the dependency topology view.
type GraphNode struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Kind       Kind   `json:"kind"`
	Group      string `json:"group"`
	Tier       int    `json:"tier"`
	Status     Status `json:"status"`
	Port       int    `json:"port,omitempty"`
	Dependents int    `json:"dependents"`
	Mode       Mode   `json:"mode"`
}

type GraphEdge struct {
	From string `json:"from"`
	To   string `json:"to"`
}

type Graph struct {
	Nodes []GraphNode `json:"nodes"`
	Edges []GraphEdge `json:"edges"`
}

// LogLine is a normalized log record.
type LogLine struct {
	At      time.Time `json:"at"`
	Level   string    `json:"level"`
	Source  string    `json:"source,omitempty"`
	Message string    `json:"message"`
}

// Counts is the status roll-up shown in the header cards.
type Counts struct {
	Total    int `json:"total"`
	Running  int `json:"running"`
	Degraded int `json:"degraded"`
	Stopped  int `json:"stopped"`
	Crashed  int `json:"crashed"`
	Managed  int `json:"managed"`
	Observed int `json:"observed"`
	Demo     int `json:"demo"`
}

// Resources is host-level pressure.
type Resources struct {
	CPUPercent      float64 `json:"cpuPercent"`
	Load1           float64 `json:"load1"`
	MemUsedBytes    int64   `json:"memUsedBytes"`
	MemTotalBytes   int64   `json:"memTotalBytes"`
	DiskUsedPercent float64 `json:"diskUsedPercent"`
	CPUCores        int     `json:"cpuCores"`
}

// Overview is the dashboard payload.
type Overview struct {
	GeneratedAt   time.Time     `json:"generatedAt"`
	Counts        Counts        `json:"counts"`
	Resources     Resources     `json:"resources"`
	ServiceCPU    float64       `json:"serviceCpu"`
	ServiceMem    int64         `json:"serviceMem"`
	Alerts        []Alert       `json:"alerts"`
	Events        []Event       `json:"events"`
	ActiveRelease int           `json:"activeRelease"`
	Uptime        int64         `json:"uptimeSec"`
	Host          string        `json:"host"`
}
