package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/sreenivas-sadhu-prabhakara/eudr-due-diligence-pack-wood-leather/internal/eudr"
)

func TestEmptyDataFileIsRefused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "register.json")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(path); err == nil {
		t.Fatal("a cut-off, empty data file opened as a new register")
	}
}

func TestFailedWriteChangesNothing(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	s, err := OpenStore(filepath.Join(dir, "register.json"))
	if err != nil {
		t.Fatal(err)
	}
	name := func() (n string) { s.Read(func(r *eudr.Register) { n = r.Exporter.Name }); return }
	rename := func(to string, fail error) error {
		return s.Write(func(r *eudr.Register) error { r.Exporter.Name = to; return fail })
	}
	if err := rename("Good", nil); err != nil {
		t.Fatal(err)
	}
	if err := rename("Rejected", errors.New("no")); err == nil || name() != "Good" {
		t.Fatalf("a rejected edit left %q in memory (err %v)", name(), err)
	}
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir, nil, 0o600); err != nil { // the folder is now a file, so every save fails
		t.Fatal(err)
	}
	if err := rename("Unsaved", nil); err == nil || name() != "Good" {
		t.Fatalf("a failed save left %q in memory (err %v)", name(), err)
	}
}

func TestCutOffAndForeignFilesAreRefused(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{"cut.json": `{"lots": [`, "list.json": `[1,2]`, "blank.json": "  \n",
		"other-tool.json": `{"format":"dti-ssf-ledger/v1","entries":[{"v":"ssf-ledger-entry-v1","seq":1}]}`, "bare.json": `{}`} {
		path := filepath.Join(dir, name)
		os.WriteFile(path, []byte(body), 0o600)
		if _, err := OpenStore(path); err == nil {
			t.Errorf("%s opened as a register", name)
		}
	}
}

func TestSavedFileReopensAndIsPrivate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "register.json")
	s, _ := OpenStore(path)
	if err := s.Write(func(r *eudr.Register) error { r.Exporter.Name = "Kept"; return nil }); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("data file mode %v %v", info.Mode(), err)
	}
	again, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	again.Read(func(r *eudr.Register) {
		if r.Exporter.Name != "Kept" {
			t.Errorf("reopened as %q", r.Exporter.Name)
		}
	})
}
