package jsonfile

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "values.json")
	s, err := OpenStore[int](path)
	if err != nil || s.Get("a") != 0 {
		t.Fatalf("new store: %d, %v", s.Get("a"), err)
	}
	if err := s.Set("a", 1); err != nil {
		t.Fatal(err)
	}
	if s, err = OpenStore[int](path); err != nil || s.Get("a") != 1 {
		t.Errorf("opened again: %d, %v", s.Get("a"), err)
	}
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if s, err = OpenStore[int](path); err == nil || s.Set("b", 2) != nil || s.Get("b") != 2 {
		t.Errorf("a damaged file must be reported and replaced, err = %v", err)
	}
}

func TestStoreKeepsValuesIfSavingFails(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	s, _ := OpenStore[int](filepath.Join(file, "values.json"))
	if err := s.Set("a", 1); err == nil || s.Get("a") != 0 {
		t.Errorf("a = %d, err = %v, want no change", s.Get("a"), err)
	}
}
