package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sreenivas-sadhu-prabhakara/mayor-s-permit-renewal-autopilot/internal/renewal"
)

func TestStoreSavesAndReloads(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "data.json")

	s, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Write(func(r *renewal.Register) error {
		r.Profile.Business = "Sunrise Homestay"
		_, err := r.Put(renewal.Document{Kind: renewal.KindMayorsPermit, Number: "BP-1"})
		return err
	}); err != nil {
		t.Fatal(err)
	}

	// A second store opened on the same file must see the saved data — the
	// "restart and it is still there" guarantee.
	again, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	again.Read(func(r *renewal.Register) {
		if r.Profile.Business != "Sunrise Homestay" {
			t.Fatalf("business not persisted: %q", r.Profile.Business)
		}
		if d, ok := r.Find(renewal.KindMayorsPermit); !ok || d.Number != "BP-1" {
			t.Fatalf("document not persisted: %+v", d)
		}
	})
}

func TestStoreRefusesAnEmptyFileRatherThanLosingData(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "data.json")
	if err := os.WriteFile(path, []byte{}, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(path); err == nil {
		t.Fatal("an empty data file must be refused, not opened as a fresh register")
	}
}

func TestStoreRefusesATruncatedFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "data.json")
	if err := os.WriteFile(path, []byte(`{"version":"mprat-v1","documents":[`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(path); err == nil {
		t.Fatal("a truncated (invalid JSON) data file must be refused")
	}
}

func TestStoreWriteFailureLeavesMemoryUntouched(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "data.json")
	s, _ := OpenStore(path)
	_ = s.Write(func(r *renewal.Register) error { r.Profile.Business = "Before"; return nil })

	// A write whose fn errors must not change memory or disk.
	err := s.Write(func(r *renewal.Register) error {
		r.Profile.Business = "After"
		return os.ErrInvalid
	})
	if err == nil {
		t.Fatal("expected the failing write to return an error")
	}
	s.Read(func(r *renewal.Register) {
		if r.Profile.Business != "Before" {
			t.Fatalf("a failed write changed memory to %q", r.Profile.Business)
		}
	})
}
