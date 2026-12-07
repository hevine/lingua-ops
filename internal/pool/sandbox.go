// Sandbox guardrails for the model pool: every destructive admin action keeps
// a before-snapshot in trash.json and an append-only audit.jsonl, so a wrong
// click on a line / pack / project / provider is recoverable without a backup.
//
// No schema migration is needed: deleted assets leave the active state and
// live in trash.json instead. A restore re-inserts the original object with
// its ID (and, for projects, its sealed token) intact.
package pool

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/pcxx/lingua-ops/internal/apperr"
)

const (
	KindProvider = "providers"
	KindLine     = "lines"
	KindPack     = "packs"
	KindProject  = "projects"
)

var trashKinds = map[string]bool{
	KindProvider: true, KindLine: true, KindPack: true, KindProject: true,
}

func (s *stateFile) lineOf(id string) *Line {
	for i := range s.Lines {
		if s.Lines[i].ID == id {
			return &s.Lines[i]
		}
	}
	return nil
}

func (s *stateFile) packOf(id string) *Pack {
	for i := range s.Packs {
		if s.Packs[i].ID == id {
			return &s.Packs[i]
		}
	}
	return nil
}

type TrashEntry struct {
	Kind      string          `json:"kind"`
	ID        string          `json:"id"`
	Label     string          `json:"label"`
	Data      json.RawMessage `json:"data"`
	DeletedAt time.Time       `json:"deletedAt"`
}

type trashFile struct {
	Entries []TrashEntry `json:"entries"`
}

type trashStore struct {
	path    string
	entries []TrashEntry
}

func newTrashStore(dir string) (*trashStore, error) {
	store := &trashStore{path: filepath.Join(dir, "trash.json"), entries: []TrashEntry{}}
	raw, err := os.ReadFile(store.path)
	if os.IsNotExist(err) {
		return store, nil
	}
	if err != nil {
		return nil, apperr.Wrap("pool_trash_read", "无法读取模型池回收站", err)
	}
	var file trashFile
	if err := json.Unmarshal(raw, &file); err != nil {
		return nil, apperr.Invalid("pool_trash_parse", "模型池回收站不是合法 JSON: "+err.Error())
	}
	if file.Entries != nil {
		store.entries = file.Entries
	}
	return store, nil
}

func (t *trashStore) save() error {
	return writeJSONAtomic(t.path, trashFile{Entries: t.entries})
}

// AuditRecord is one admin write. Snapshot holds the object BEFORE the change.
type AuditRecord struct {
	At       time.Time       `json:"at"`
	Action   string          `json:"action"`
	Kind     string          `json:"kind"`
	ID       string          `json:"id"`
	Label    string          `json:"label"`
	Snapshot json.RawMessage `json:"snapshot,omitempty"`
}

func (m *Module) auditPath() string {
	return filepath.Join(m.cfg.DataDir, "pool", "audit.jsonl")
}

// auditLocked appends a write record. Callers must hold m.mu. Audit failures
// are deliberately non-fatal: the pool write itself still succeeds.
func (m *Module) auditLocked(action, kind, id, label string, value any) {
	record := AuditRecord{At: time.Now(), Action: action, Kind: kind, ID: id, Label: label}
	if value != nil {
		if raw, err := json.Marshal(value); err == nil {
			record.Snapshot = raw
		}
	}
	line, err := json.Marshal(record)
	if err != nil {
		return
	}
	file, err := os.OpenFile(m.auditPath(), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return
	}
	defer file.Close()
	_, _ = file.Write(append(line, '\n'))
}

// trashLocked keeps the before-image of an asset. Callers must hold m.mu and
// persist the trash store as part of the same mutation.
func (m *Module) trashLocked(kind, id, label string, value any) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return apperr.Wrap("pool_trash_marshal", "无法保存删除前快照", err)
	}
	m.trash.entries = append(m.trash.entries, TrashEntry{
		Kind: kind, ID: id, Label: label, Data: raw, DeletedAt: time.Now(),
	})
	return m.trash.save()
}

func (m *Module) readOnly() bool {
	return m.cfg.ReadOnly || m.cfg.PoolReadOnly
}

func (m *Module) ListTrash() []TrashEntry {
	m.mu.RLock()
	defer m.mu.RUnlock()
	// 必须是非 nil 切片：空回收站要序列化成 []，不能是 null。
	// 前端拿 entries 直接 .map，null 会在渲染期抛错，整页被 ErrorBoundary 接住。
	out := make([]TrashEntry, 0, len(m.trash.entries))
	out = append(out, m.trash.entries...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].DeletedAt.After(out[j].DeletedAt) })
	return out
}

func (m *Module) ListAudit(limit int) []AuditRecord {
	file, err := os.Open(m.auditPath())
	if err != nil {
		return []AuditRecord{}
	}
	defer file.Close()
	out := []AuditRecord{}
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		var record AuditRecord
		if json.Unmarshal(scanner.Bytes(), &record) == nil {
			out = append(out, record)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At.After(out[j].At) })
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out
}

// RestoreAsset re-inserts a trashed asset with its original ID. For a project
// this also restores the sealed token, so existing integrations keep working.
func (m *Module) RestoreAsset(kind, id string) error {
	kind = strings.TrimSpace(kind)
	if !trashKinds[kind] {
		return apperr.Invalid("invalid_trash_kind", "回收站资产类型不支持: "+kind)
	}
	return m.mutateErr(func(s *stateFile) error {
		index := -1
		for i := range m.trash.entries {
			if m.trash.entries[i].Kind == kind && m.trash.entries[i].ID == id {
				index = i
				break
			}
		}
		if index < 0 {
			return apperr.NotFound("trash_not_found", "回收站里没有这个资产: "+id)
		}
		entry := m.trash.entries[index]
		switch kind {
		case KindProvider:
			var value Provider
			if err := json.Unmarshal(entry.Data, &value); err != nil {
				return apperr.Wrap("pool_restore", "快照损坏", err)
			}
			if s.providerOf(value.ID) != nil {
				return apperr.Conflict("asset_exists", "平台已存在: "+value.ID)
			}
			s.Providers = append(s.Providers, value)
		case KindLine:
			var value Line
			if err := json.Unmarshal(entry.Data, &value); err != nil {
				return apperr.Wrap("pool_restore", "快照损坏", err)
			}
			if s.lineOf(value.ID) != nil {
				return apperr.Conflict("asset_exists", "线路已存在: "+value.ID)
			}
			s.Lines = append(s.Lines, value)
		case KindPack:
			var value Pack
			if err := json.Unmarshal(entry.Data, &value); err != nil {
				return apperr.Wrap("pool_restore", "快照损坏", err)
			}
			if s.packOf(value.ID) != nil {
				return apperr.Conflict("asset_exists", "资源包已存在: "+value.ID)
			}
			s.Packs = append(s.Packs, value)
		case KindProject:
			var value Project
			if err := json.Unmarshal(entry.Data, &value); err != nil {
				return apperr.Wrap("pool_restore", "快照损坏", err)
			}
			for _, project := range s.Projects {
				if project.ID == value.ID {
					return apperr.Conflict("asset_exists", "项目已存在: "+value.ID)
				}
			}
			s.Projects = append(s.Projects, value)
		}
		m.trash.entries = append(m.trash.entries[:index], m.trash.entries[index+1:]...)
		if err := m.trash.save(); err != nil {
			return err
		}
		m.auditLocked("restore", kind, id, entry.Label, nil)
		return nil
	})
}

// PurgeAsset permanently removes a trashed asset. This is the only irreversible
// pool operation and must require an explicit second confirmation in the UI.
func (m *Module) PurgeAsset(kind, id string) error {
	if !trashKinds[kind] {
		return apperr.Invalid("invalid_trash_kind", "回收站资产类型不支持: "+kind)
	}
	return m.mutateErr(func(s *stateFile) error {
		for i := range m.trash.entries {
			if m.trash.entries[i].Kind == kind && m.trash.entries[i].ID == id {
				entry := m.trash.entries[i]
				m.trash.entries = append(m.trash.entries[:i], m.trash.entries[i+1:]...)
				if err := m.trash.save(); err != nil {
					return err
				}
				m.auditLocked("purge", kind, id, entry.Label, nil)
				return nil
			}
		}
		return apperr.NotFound("trash_not_found", "回收站里没有这个资产: "+id)
	})
}
