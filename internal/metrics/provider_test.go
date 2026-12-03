package metrics

import (
	"path/filepath"
	"testing"

	"github.com/pcxx/lingua-ops/internal/config"
)

// TestChainFallsBackToHost covers the last rung of the priority list: with no
// cAdvisor and no cgroup mount, a developer laptop must keep working through
// the macOS provider.
func TestChainFallsBackToHost(t *testing.T) {
	dir := t.TempDir()
	set := Chain(config.Config{
		DataDir:       dir,
		CgroupRoot:    filepath.Join(dir, "no-cgroup-here"),
		MetricsSource: "auto",
	})
	if got := set.Host.Name(); got != "host" {
		t.Fatalf("host provider = %q, want host", got)
	}
	if set.Service == nil {
		t.Fatal("service provider must never be nil")
	}
}

func TestChainExplicitCadvisorWithoutURLIsUnavailable(t *testing.T) {
	set := Chain(config.Config{DataDir: t.TempDir(), MetricsSource: "cadvisor"})
	if got := set.Host.Name(); got != "unavailable" {
		t.Fatalf("host provider = %q, want unavailable", got)
	}
	_, meta, err := set.Host.Sample(nil)
	if err == nil {
		t.Fatal("explicit cadvisor without a URL must return an error")
	}
	if meta.Confidence != ConfidenceNone || meta.Kind != "unavailable" {
		t.Fatalf("meta = %+v, want unavailable/none", meta)
	}
}

func TestChainExplicitCgroupWithoutMountIsUnavailable(t *testing.T) {
	dir := t.TempDir()
	set := Chain(config.Config{
		DataDir:       dir,
		CgroupRoot:    filepath.Join(dir, "missing"),
		MetricsSource: "cgroup",
	})
	if got := set.Host.Name(); got != "unavailable" {
		t.Fatalf("explicit cgroup must not fall back, got %q", got)
	}
}

func TestChainExplicitHostStaysHost(t *testing.T) {
	set := Chain(config.Config{DataDir: t.TempDir(), MetricsSource: "host"})
	if got := set.Host.Name(); got != "host" {
		t.Fatalf("host provider = %q, want host", got)
	}
}
