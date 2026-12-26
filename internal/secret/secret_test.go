package secret

import (
	"bytes"
	"errors"
	"testing"
)

type memory struct {
	data    []byte
	loadErr error
	saveErr error
	saves   int
}

func (m *memory) Load() ([]byte, error) { return m.data, m.loadErr }

func (m *memory) Save(data []byte) error {
	m.saves++
	if m.saveErr != nil {
		return m.saveErr
	}
	m.data = data
	return nil
}

func get(t *testing.T, v *Vault, key string) string {
	t.Helper()
	var value string
	if _, err := v.Get(key, &value); err != nil {
		t.Fatal(err)
	}
	return value
}

func TestSecretsSurviveRestart(t *testing.T) {
	m := &memory{}
	v := NewVault(m)
	for _, key := range []string{"a", "b"} {
		if err := v.Set(key, "secret "+key); err != nil {
			t.Fatal(err)
		}
	}
	v = NewVault(m)
	if got := get(t, v, "a"); got != "secret a" {
		t.Errorf("a = %q", got)
	}
	if err := v.Keep([]string{"b"}); err != nil {
		t.Fatal(err)
	}
	v = NewVault(m)
	if a, b := get(t, v, "a"), get(t, v, "b"); a != "" || b != "secret b" {
		t.Errorf("after Keep: a = %q, b = %q", a, b)
	}
	if err := errors.Join(v.Delete("b"), v.Delete("unknown")); err != nil {
		t.Fatal(err)
	}
	if b := get(t, NewVault(m), "b"); b != "" {
		t.Errorf("after Delete: b = %q", b)
	}
	if err := v.Set("b", "secret b"); err != nil {
		t.Fatal(err)
	}
	saves := m.saves
	if err := v.Set("b", "secret b"); err != nil || m.saves != saves {
		t.Errorf("unchanged value: err = %v, saved %d times", err, m.saves-saves)
	}
}

func TestDeniedAccessKeepsSecrets(t *testing.T) {
	m := &memory{data: []byte(`{"a":"old"}`), loadErr: errors.New("denied")}
	v := NewVault(m)
	if err := v.Set("b", "new"); err == nil || m.saves != 0 {
		t.Fatalf("err = %v, saves = %d, want an error and no save", err, m.saves)
	}
	m.loadErr = nil
	if _, err := v.Get("a", new(string)); err == nil {
		t.Error("asked the keychain again by itself")
	}
	v.Retry() // the user allows it on the next try
	if got := get(t, v, "a"); got != "old" {
		t.Errorf("a = %q, want the old secret", got)
	}
}

func TestFailedSaveKeepsOldValue(t *testing.T) {
	m := &memory{data: []byte(`{"a":"old"}`), saveErr: errors.New("locked")}
	v := NewVault(m)
	if err := v.Set("a", "new"); err == nil {
		t.Error("Set returned no error")
	}
	if got := get(t, v, "a"); got != "old" {
		t.Errorf("a = %q, want %q", got, "old")
	}
}

func TestDamagedEntryDoesNotLeak(t *testing.T) {
	_, err := NewVault(&memory{data: []byte(`{"a":"hunter2`)}).Get("a", new(string))
	if err == nil || bytes.Contains([]byte(err.Error()), []byte("hunter2")) {
		t.Errorf("err = %v", err)
	}
}

func TestChunks(t *testing.T) {
	entries := map[string]string{}
	get := func(name string) (string, bool, error) { v, ok := entries[name]; return v, ok, nil }
	remove := func(name string) error { delete(entries, name); return nil }
	var failOn string
	set := func(name, value string) error {
		if name == failOn {
			return errors.New("full")
		}
		if len(value) > 100 {
			t.Errorf("%s has %d bytes", name, len(value))
		}
		entries[name] = value
		return nil
	}
	if data, err := loadChunks(get); data != nil || err != nil {
		t.Errorf("empty keychain: %q, %v", data, err)
	}
	long, short := bytes.Repeat([]byte("ä1"), 300), []byte("{}")
	for _, want := range [][]byte{long, short, long} {
		if err := saveChunks(want, 100, get, set, remove); err != nil {
			t.Fatal(err)
		}
		if got, err := loadChunks(get); err != nil || !bytes.Equal(got, want) {
			t.Errorf("got %d bytes, %v, want %d", len(got), err, len(want))
		}
	}
	saveShort := func() error { return saveChunks(short, 100, get, set, remove) }
	failOn = "head"
	if err := saveShort(); err == nil {
		t.Error("interrupted save returned no error")
	}
	if got, err := loadChunks(get); err != nil || !bytes.Equal(got, long) {
		t.Errorf("interrupted save lost the old data: %d bytes, %v", len(got), err)
	}
	failOn = ""
	if err := saveShort(); err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Errorf("%d entries left, want head and one chunk", len(entries))
	}
}
