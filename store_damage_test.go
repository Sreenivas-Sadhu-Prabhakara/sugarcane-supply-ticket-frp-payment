package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/sugarcane-supply-ticket-frp-payment/internal/cane"
)

func TestEmptyOrDamagedDataFileIsRefused(t *testing.T) {
	for name, body := range map[string]string{
		"empty":     "",
		"cut off":   `{"format":"sugarcane-frp-register-v1","entries":[{"seq":1,`,
		"foreign":   `{"format":"something-else","entries":[]}`,
		"{}":        `{}`, // review: opened as an empty register
		"null":      `null`,
		"no format": `{"entries":[]}`,
		"reordered": `{"format":"sugarcane-frp-register-v1","entries":[{"seq":2,"kind":"void","target":1}]}`,
	} {
		path := filepath.Join(t.TempDir(), "register.json")
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := OpenStore(path); err == nil {
			t.Errorf("%s data file opened as if it were good", name)
		}
	}
}

func TestFailedWriteChangesNothing(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	s, err := OpenStore(filepath.Join(dir, "register.json"))
	if err != nil {
		t.Fatal(err)
	}
	count := func() (n int) { s.Read(func(r *cane.Register) { n = len(r.Entries) }); return }
	add := func(fail error) error {
		return s.Write(func(r *cane.Register) error {
			if _, err := r.SetLaw(cane.DefaultLaw(), "test", time.Now()); err != nil {
				return err
			}
			return fail
		})
	}
	if err := add(nil); err != nil {
		t.Fatal(err)
	}
	if err := add(errors.New("no")); err == nil || count() != 1 {
		t.Fatalf("a rejected entry stayed in memory (%d entries, err %v)", count(), err)
	}
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir, nil, 0o600); err != nil { // the folder is now a file, so every save fails
		t.Fatal(err)
	}
	if err := add(nil); err == nil || count() != 1 {
		t.Fatalf("a failed save left the entry in memory (%d entries, err %v)", count(), err)
	}
}

func TestReopenKeepsEverything(t *testing.T) {
	path := filepath.Join(t.TempDir(), "register.json")
	s, _ := OpenStore(path)
	if err := s.Write(func(r *cane.Register) error {
		_, err := r.SetLaw(cane.DefaultLaw(), "kept", time.Now())
		return err
	}); err != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(path)
	if info.Mode().Perm() != 0o600 {
		t.Errorf("data file mode %v, want 0600", info.Mode().Perm())
	}
	again, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	again.Read(func(r *cane.Register) {
		if len(r.Entries) != 1 || !strings.Contains(r.Entries[0].Reason, "kept") {
			t.Errorf("reopened register %+v", r.Entries)
		}
	})
}
