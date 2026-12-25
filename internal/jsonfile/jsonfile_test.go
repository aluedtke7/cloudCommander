package jsonfile

import (
	"os"
	"path/filepath"
	"testing"
)

type value struct{ Name string }

func TestWriteThenRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "new", "value.json")
	for _, name := range []string{"first", "second"} {
		if err := Write(path, value{name}); err != nil {
			t.Fatalf("Write: %v", err)
		}
		var got value
		if err := Read(path, &got); err != nil {
			t.Fatalf("Read: %v", err)
		}
		if got.Name != name {
			t.Errorf("Name = %q, want %q", got.Name, name)
		}
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Errorf("found %d files, want no temporary files left over", len(entries))
	}
}

func TestReadMissingFileKeepsValue(t *testing.T) {
	got := value{"default"}
	if err := Read(filepath.Join(t.TempDir(), "missing.json"), &got); err != nil {
		t.Fatalf("Read: %v", err)
	}
	if got.Name != "default" {
		t.Errorf("Name = %q, want default", got.Name)
	}
}

func TestReadInvalidFileKeepsCopy(t *testing.T) {
	path := filepath.Join(t.TempDir(), "value.json")
	if err := os.WriteFile(path, []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	var got value
	if err := Read(path, &got); err == nil {
		t.Error("Read returned no error for invalid JSON")
	}
	data, err := os.ReadFile(path + ".invalid")
	if err != nil {
		t.Fatalf("invalid file was not kept: %v", err)
	}
	if string(data) != "{broken" {
		t.Errorf("kept content = %q", data)
	}
}
