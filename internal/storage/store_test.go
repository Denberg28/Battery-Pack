package storage

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Denberg28/Battery-Pack/internal/domain"
)

func TestStoreCRUDAndBackupRecovery(t *testing.T) {
	dir := t.TempDir()
	store, err := Open(dir)
	if err != nil {
		t.Fatalf("Open fresh store: %v", err)
	}

	// Fresh store seeds one sample pack
	initial := store.ListSummaries()
	if len(initial) != 1 {
		t.Fatalf("expected 1 starter project, got %d", len(initial))
	}

	// Create a new project (also creates sessions.json.bak from previous save)
	created, err := store.Create(domain.Project{
		Name: "12V LiFePO4 Field Box",
		Spec: domain.PackSpec{
			Chemistry:         "lifepo4",
			CellFormat:        "32700",
			Series:            4,
			Parallel:          2,
			CellCapacityMah:   6000,
			CellMaxDischargeA: 18,
			TargetLoadA:       20,
			PeakLoadA:         30,
		},
	})
	if err != nil {
		t.Fatalf("Create project: %v", err)
	}

	// Update project so backup holds the two-project state
	created.Notes = "Updated bench notes"
	updated, err := store.Update(created.ID, created)
	if err != nil {
		t.Fatalf("Update project: %v", err)
	}
	if updated.Notes != "Updated bench notes" {
		t.Fatalf("unexpected notes: %q", updated.Notes)
	}

	// Corrupt primary sessions.json and reopen store -> must recover from .bak
	if err := os.WriteFile(store.FilePath(), []byte("{corrupt-json!!!"), 0o644); err != nil {
		t.Fatalf("write corrupt file: %v", err)
	}

	recovered, err := Open(dir)
	if err != nil {
		t.Fatalf("Open after corruption: %v", err)
	}
	if !strings.Contains(recovered.RecoveryNotice(), "restored from backup") {
		t.Fatalf("expected backup recovery notice, got %q", recovered.RecoveryNotice())
	}
	if _, err := recovered.Get(created.ID); err != nil {
		t.Fatalf("expected created project to survive corruption via backup, got %v", err)
	}

	// Verify corrupt file was archived rather than silently destroyed
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("readdir: %v", err)
	}
	foundCorruptArchive := false
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "sessions.json.corrupt-") {
			foundCorruptArchive = true
			break
		}
	}
	if !foundCorruptArchive {
		t.Fatalf("expected archived corrupt file in %s", filepath.Base(dir))
	}

	// Delete works and returns ErrNotFound on repeat
	if err := recovered.Delete(created.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if err := recovered.Delete(created.ID); err != ErrNotFound {
		t.Fatalf("expected ErrNotFound on second delete, got %v", err)
	}
}

func TestStoreImportValidation(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("Open: %v", err)
	}

	if _, err := store.ImportProject([]byte(`{"name":"Bad","spec":{"chemistry":"unknown","series":0}}`)); err == nil {
		t.Fatalf("expected error importing invalid spec")
	}

	validJSON := `{
		"name": "Imported 7S3P Pack",
		"spec": {
			"chemistry": "li-ion",
			"cellFormat": "21700",
			"series": 7,
			"parallel": 3,
			"cellCapacityMah": 4500,
			"cellMaxDischargeA": 15,
			"targetLoadA": 25,
			"peakLoadA": 35
		}
	}`
	imported, err := store.ImportProject([]byte(validJSON))
	if err != nil {
		t.Fatalf("ImportProject valid JSON failed: %v", err)
	}
	if imported.Spec.Series != 7 || imported.Spec.Parallel != 3 {
		t.Fatalf("unexpected imported spec: %+v", imported.Spec)
	}
}
