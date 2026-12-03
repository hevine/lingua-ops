package store

import (
	"os"
	"path/filepath"
	"strings"
)

// ResolvePath turns a path stored in the registry into an absolute one.
//
// Relative entries are interpreted against the directory that holds
// registry.json, so a whole workspace can be moved, cloned or renamed without
// editing the registry. Absolute paths pass through unchanged.
func (s *Store) ResolvePath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	if p == "~" || strings.HasPrefix(p, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			p = filepath.Join(home, strings.TrimPrefix(strings.TrimPrefix(p, "~"), "/"))
		}
	}
	if filepath.IsAbs(p) {
		return filepath.Clean(p)
	}
	return filepath.Clean(filepath.Join(filepath.Dir(s.cfg.RegistryPath), p))
}

// ResolveCommand resolves a service command.
//
//   - A bare name ("node", "python3") is returned as-is so exec looks it up on
//     PATH; turning it into a path would break that lookup.
//   - A relative path containing a separator is resolved against the service's
//     (already resolved) working directory, matching how a shell would behave
//     when run inside that directory.
//   - An absolute path is returned unchanged.
func (s *Store) ResolveCommand(command, cwd string) string {
	command = strings.TrimSpace(command)
	if command == "" || !strings.ContainsRune(command, os.PathSeparator) {
		return command
	}
	if filepath.IsAbs(command) {
		return filepath.Clean(command)
	}
	return filepath.Clean(filepath.Join(cwd, command))
}
