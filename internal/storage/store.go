package storage

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Denberg28/Battery-Pack/internal/domain"
)

const (
	CurrentSchemaVersion = 1
	storeFileName        = "sessions.json"
	backupFileName       = "sessions.json.bak"
)

var ErrNotFound = errors.New("project not found")

type diskEnvelope struct {
	SchemaVersion int              `json:"schemaVersion"`
	SavedAt       time.Time        `json:"savedAt"`
	Projects      []domain.Project `json:"projects"`
}

/* Storage — Path resolution
   Checks for a portable ./data folder beside the executable first; otherwise
   falls back to %LOCALAPPDATA%\BatteryPackGuide on Windows or
   ~/.local/share/BatteryPackGuide on Unix systems. */

func DefaultDataDir() (string, error) {
	if exe, err := os.Executable(); err == nil {
		portableDir := filepath.Join(filepath.Dir(exe), "data")
		if info, statErr := os.Stat(portableDir); statErr == nil && info.IsDir() {
			return portableDir, nil
		}
	}

	if runtime.GOOS == "windows" {
		if localAppData := os.Getenv("LOCALAPPDATA"); localAppData != "" {
			return filepath.Join(localAppData, "BatteryPackGuide"), nil
		}
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve user home dir: %w", err)
	}
	return filepath.Join(home, ".local", "share", "BatteryPackGuide"), nil
}

/* Storage — Store lifecycle and corruption recovery
   Owns all persisted project state behind a read/write mutex. If sessions.json
   is corrupted, preserves it as sessions.json.corrupt-<timestamp> and falls
   back to sessions.json.bak automatically. */

type Store struct {
	mu             sync.RWMutex
	dir            string
	filePath       string
	backupPath     string
	projects       map[string]domain.Project
	recoveryNotice string
}

func Open(dataDir string) (*Store, error) {
	if strings.TrimSpace(dataDir) == "" {
		var err error
		dataDir, err = DefaultDataDir()
		if err != nil {
			return nil, err
		}
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, fmt.Errorf("create data directory %s: %w", dataDir, err)
	}

	s := &Store{
		dir:        dataDir,
		filePath:   filepath.Join(dataDir, storeFileName),
		backupPath: filepath.Join(dataDir, backupFileName),
		projects:   make(map[string]domain.Project),
	}

	if err := s.load(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) DataDir() string {
	return s.dir
}

func (s *Store) FilePath() string {
	return s.filePath
}

func (s *Store) RecoveryNotice() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.recoveryNotice
}

func (s *Store) load() error {
	raw, err := os.ReadFile(s.filePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			// Fresh install: seed one clearly labeled starter example pack.
			sample := newStarterProject()
			s.projects[sample.ID] = sample
			return s.persistLocked()
		}
		return fmt.Errorf("read store file: %w", err)
	}

	env, decodeErr := decodeEnvelope(raw)
	if decodeErr == nil {
		s.populateLocked(env.Projects)
		return nil
	}

	// Primary store is corrupted: quarantine it without losing forensic copy.
	corruptCopy := fmt.Sprintf("%s.corrupt-%s", s.filePath, time.Now().UTC().Format("20060102-150405"))
	_ = os.Rename(s.filePath, corruptCopy)

	if bakRaw, bakErr := os.ReadFile(s.backupPath); bakErr == nil {
		if bakEnv, bakDecodeErr := decodeEnvelope(bakRaw); bakDecodeErr == nil {
			s.populateLocked(bakEnv.Projects)
			s.recoveryNotice = fmt.Sprintf("Primary sessions.json was corrupted (archived to %s) and automatically restored from backup.", filepath.Base(corruptCopy))
			return s.persistLocked()
		}
	}

	sample := newStarterProject()
	s.projects[sample.ID] = sample
	s.recoveryNotice = fmt.Sprintf("Primary sessions.json was corrupted (archived to %s) and no valid backup was found; initialized a clean workspace.", filepath.Base(corruptCopy))
	return s.persistLocked()
}

func decodeEnvelope(raw []byte) (diskEnvelope, error) {
	var env diskEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return diskEnvelope{}, err
	}
	if env.Projects == nil {
		env.Projects = []domain.Project{}
	}
	return env, nil
}

func (s *Store) populateLocked(list []domain.Project) {
	s.projects = make(map[string]domain.Project, len(list))
	for _, p := range list {
		if p.ID == "" {
			p.ID = newID()
		}
		if p.CheckedSteps == nil {
			p.CheckedSteps = map[string]bool{}
		}
		if p.Cells == nil {
			p.Cells = []domain.CellEntry{}
		}
		if p.HarnessReadings == nil {
			p.HarnessReadings = []domain.HarnessReading{}
		}
		s.projects[p.ID] = p
	}
}

/* Storage — Atomic write
   Writes formatted JSON to a temporary file in the same directory, calls Sync,
   copies the current valid file to sessions.json.bak, and atomically replaces
   sessions.json. */

func (s *Store) persistLocked() error {
	list := make([]domain.Project, 0, len(s.projects))
	for _, p := range s.projects {
		list = append(list, p)
	}
	sort.Slice(list, func(i, j int) bool {
		return list[i].UpdatedAt.After(list[j].UpdatedAt)
	})

	env := diskEnvelope{
		SchemaVersion: CurrentSchemaVersion,
		SavedAt:       time.Now().UTC(),
		Projects:      list,
	}

	data, err := json.MarshalIndent(env, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal store: %w", err)
	}
	data = append(data, '\n')

	tmpPath := s.filePath + ".tmp"
	f, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return fmt.Errorf("create temp store file: %w", err)
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		_ = os.Remove(tmpPath)
		return fmt.Errorf("write temp store file: %w", err)
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		_ = os.Remove(tmpPath)
		return fmt.Errorf("sync temp store file: %w", err)
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("close temp store file: %w", err)
	}

	// Preserve last known-good file as backup before replacing.
	if existing, readErr := os.ReadFile(s.filePath); readErr == nil && len(existing) > 0 {
		_ = os.WriteFile(s.backupPath, existing, 0o644)
	}

	// On Windows, os.Rename onto an existing destination can fail on some older setups;
	// Go 1.24 handles ReplaceFile semantics, with a safe fallback if needed.
	if err := os.Rename(tmpPath, s.filePath); err != nil {
		if removeErr := os.Remove(s.filePath); removeErr == nil {
			if retryErr := os.Rename(tmpPath, s.filePath); retryErr == nil {
				return nil
			}
		}
		_ = os.Remove(tmpPath)
		return fmt.Errorf("replace store file: %w", err)
	}
	return nil
}

/* Storage — CRUD operations
   All public mutations validate specs and clone maps/slices to prevent aliasing. */

func (s *Store) ListSummaries() []domain.ProjectSummary {
	s.mu.RLock()
	defer s.mu.RUnlock()

	summaries := make([]domain.ProjectSummary, 0, len(s.projects))
	for _, p := range s.projects {
		eval := domain.EvaluateProject(p)
		summaries = append(summaries, domain.ProjectSummary{
			ID:              p.ID,
			Name:            p.Name,
			Chemistry:       p.Spec.Chemistry,
			ConfigLabel:     fmt.Sprintf("%dS%dP", p.Spec.Series, p.Spec.Parallel),
			NominalVoltageV: eval.NominalVoltageV,
			EnergyWh:        eval.PackEnergyWh,
			CompletedSteps:  eval.CompletedSteps,
			TotalSteps:      eval.TotalSteps,
			SafetyStatus:    eval.OverallStatus,
			UpdatedAt:       p.UpdatedAt,
		})
	}
	sort.Slice(summaries, func(i, j int) bool {
		return summaries[i].UpdatedAt.After(summaries[j].UpdatedAt)
	})
	return summaries
}

func (s *Store) Get(id string) (domain.Project, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	p, ok := s.projects[id]
	if !ok {
		return domain.Project{}, ErrNotFound
	}
	return cloneProject(p), nil
}

func (s *Store) Create(p domain.Project) (domain.Project, error) {
	if strings.TrimSpace(p.Name) == "" {
		p.Name = "Untitled Battery Pack"
	}
	if err := domain.ValidateSpec(p.Spec); err != nil {
		return domain.Project{}, err
	}

	now := time.Now().UTC()
	p.SchemaVersion = CurrentSchemaVersion
	p.ID = newID()
	p.CreatedAt = now
	p.UpdatedAt = now
	if p.CheckedSteps == nil {
		p.CheckedSteps = map[string]bool{}
	}
	if p.Cells == nil {
		p.Cells = []domain.CellEntry{}
	}
	if p.HarnessReadings == nil {
		p.HarnessReadings = []domain.HarnessReading{}
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.projects[p.ID] = cloneProject(p)
	if err := s.persistLocked(); err != nil {
		delete(s.projects, p.ID)
		return domain.Project{}, err
	}
	return cloneProject(p), nil
}

func (s *Store) Update(id string, p domain.Project) (domain.Project, error) {
	if strings.TrimSpace(p.Name) == "" {
		p.Name = "Untitled Battery Pack"
	}
	if err := domain.ValidateSpec(p.Spec); err != nil {
		return domain.Project{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	existing, ok := s.projects[id]
	if !ok {
		return domain.Project{}, ErrNotFound
	}

	p.SchemaVersion = CurrentSchemaVersion
	p.ID = id
	p.CreatedAt = existing.CreatedAt
	p.UpdatedAt = time.Now().UTC()
	if p.CheckedSteps == nil {
		p.CheckedSteps = map[string]bool{}
	}
	if p.Cells == nil {
		p.Cells = []domain.CellEntry{}
	}
	if p.HarnessReadings == nil {
		p.HarnessReadings = []domain.HarnessReading{}
	}

	prev := existing
	s.projects[id] = cloneProject(p)
	if err := s.persistLocked(); err != nil {
		s.projects[id] = prev
		return domain.Project{}, err
	}
	return cloneProject(p), nil
}

func (s *Store) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	prev, ok := s.projects[id]
	if !ok {
		return ErrNotFound
	}
	delete(s.projects, id)
	if err := s.persistLocked(); err != nil {
		s.projects[id] = prev
		return err
	}
	return nil
}

func (s *Store) ImportProject(raw []byte) (domain.Project, error) {
	var p domain.Project
	if err := json.Unmarshal(raw, &p); err != nil {
		return domain.Project{}, fmt.Errorf("invalid project JSON: %w", err)
	}
	if err := domain.ValidateSpec(p.Spec); err != nil {
		return domain.Project{}, err
	}
	if strings.TrimSpace(p.Name) == "" {
		p.Name = "Imported Battery Pack"
	}
	return s.Create(p)
}

func cloneProject(p domain.Project) domain.Project {
	cp := p
	cp.Cells = make([]domain.CellEntry, len(p.Cells))
	copy(cp.Cells, p.Cells)
	cp.CheckedSteps = make(map[string]bool, len(p.CheckedSteps))
	for k, v := range p.CheckedSteps {
		cp.CheckedSteps[k] = v
	}
	cp.HarnessReadings = make([]domain.HarnessReading, len(p.HarnessReadings))
	for i, r := range p.HarnessReadings {
		hr := domain.HarnessReading{PinIndex: r.PinIndex}
		if r.MeasuredV != nil {
			v := *r.MeasuredV
			hr.MeasuredV = &v
		}
		cp.HarnessReadings[i] = hr
	}
	return cp
}

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return "pack-" + hex.EncodeToString(b)
}

func newStarterProject() domain.Project {
	now := time.Now().UTC()
	return domain.Project{
		SchemaVersion: CurrentSchemaVersion,
		ID:            "pack-starter-4s2p",
		Name:          "Sample: 4S2P 14.4V Li-ion Bench Pack",
		Notes:         "Starter sample pack so you can inspect the safety calculator, cell grading auto-binner, Top/Bottom SVG polarity diagram, and Phase 8 BMS harness gate. Edit freely or click '+ New Pack'.",
		Spec: domain.PackSpec{
			Chemistry:         "li-ion",
			CellFormat:        "18650",
			Series:            4,
			Parallel:          2,
			CellCapacityMah:   3000,
			CellMaxDischargeA: 10,
			CellInternalMohm:  28,
			TargetLoadA:       12,
			PeakLoadA:         18,
			ReferenceCellV:    3.70,
		},
		Cells: []domain.CellEntry{
			{ID: "C01", VoltageV: 3.702, CapacityMah: 2980, InternalMohm: 27},
			{ID: "C02", VoltageV: 3.705, CapacityMah: 3020, InternalMohm: 28},
			{ID: "C03", VoltageV: 3.698, CapacityMah: 2995, InternalMohm: 28},
			{ID: "C04", VoltageV: 3.701, CapacityMah: 3010, InternalMohm: 27},
			{ID: "C05", VoltageV: 3.704, CapacityMah: 2975, InternalMohm: 29},
			{ID: "C06", VoltageV: 3.699, CapacityMah: 3025, InternalMohm: 28},
			{ID: "C07", VoltageV: 3.700, CapacityMah: 3005, InternalMohm: 27},
			{ID: "C08", VoltageV: 3.703, CapacityMah: 2990, InternalMohm: 28},
		},
		CheckedSteps: map[string]bool{
			"p1-clear-bench":    true,
			"p1-remove-jewelry": true,
		},
		HarnessReadings: []domain.HarnessReading{},
		CreatedAt:       now,
		UpdatedAt:       now,
	}
}
