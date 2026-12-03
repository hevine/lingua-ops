package store

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/pcxx/lingua-ops/internal/config"
)

func pathStore(t *testing.T) *Store {
	t.Helper()
	return &Store{cfg: config.Config{RegistryPath: filepath.Join("/", "srv", "projects", "lingua-ops", "config", "registry.json")}}
}

func TestResolvePathRelativeToRegistryDir(t *testing.T) {
	s := pathStore(t)
	cases := map[string]string{
		"":                     "",
		"services":             "/srv/projects/lingua-ops/config/services",
		"./services":           "/srv/projects/lingua-ops/config/services",
		"../waiyu-baodian":     "/srv/projects/lingua-ops/waiyu-baodian",
		"../../waiyu-baodian":   "/srv/projects/waiyu-baodian",
		"../waiyu-baodian/local-asr/logs/asr-local.log": "/srv/projects/lingua-ops/waiyu-baodian/local-asr/logs/asr-local.log",
		"/usr/local/bin/node":  "/usr/local/bin/node",
		"/a/./b/../c":          "/a/c",
	}
	for in, want := range cases {
		if got := s.ResolvePath(in); got != want {
			t.Errorf("ResolvePath(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestResolvePathExpandsHome(t *testing.T) {
	s := pathStore(t)
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no home directory")
	}
	if got, want := s.ResolvePath("~/tools/app"), filepath.Join(home, "tools", "app"); got != want {
		t.Errorf("ResolvePath(~/tools/app) = %q, want %q", got, want)
	}
}

func TestResolveCommand(t *testing.T) {
	s := pathStore(t)
	cwd := "/srv/projects/waiyu-baodian"
	cases := []struct{ in, want string }{
		{"node", "node"},
		{"python3", "python3"},
		{"", ""},
		{"node_modules/.bin/tsx", "/srv/projects/waiyu-baodian/node_modules/.bin/tsx"},
		{"./bin/app", "/srv/projects/waiyu-baodian/bin/app"},
		{"/usr/local/bin/node", "/usr/local/bin/node"},
	}
	for _, c := range cases {
		if got := s.ResolveCommand(c.in, cwd); got != c.want {
			t.Errorf("ResolveCommand(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// A relative command must be resolved against the service's resolved cwd, not
// against the registry directory.
func TestResolveCommandAgainstResolvedCwd(t *testing.T) {
	s := pathStore(t)
	cwd := s.ResolvePath("../../waiyu-baodian")
	want := "/srv/projects/waiyu-baodian/node_modules/.bin/tsx"
	if got := s.ResolveCommand("node_modules/.bin/tsx", cwd); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
