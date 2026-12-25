package settings

import (
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/aluedtke7/cloudCommander/internal/locale"
)

var (
	system   = System{Language: locale.German, Style: StyleMac}
	defaults = Settings{Language: LanguageSystem, Style: StyleSystem, Theme: ThemeSystem, Icon: IconGlass, RestoreWindow: true, CheckForUpdates: true}
)

func open(t *testing.T, path string, onChange func(View)) *Service {
	t.Helper()
	s, err := Open(path, system, onChange)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	return s
}

func TestDefaultsFollowSystem(t *testing.T) {
	got := open(t, filepath.Join(t.TempDir(), "settings.json"), nil).Get()
	if got.Settings != defaults {
		t.Errorf("Settings = %+v, want %+v", got.Settings, defaults)
	}
	if got.ActiveLanguage != locale.German || got.ActiveStyle != StyleMac {
		t.Errorf("active = %q, %q, want the system's", got.ActiveLanguage, got.ActiveStyle)
	}
}

func TestSaveSurvivesRestartAndNotifies(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	var notified []View
	want := Settings{Language: LanguageEnglish, Style: StyleClassic, Theme: ThemeDark, Icon: IconNeon}
	if err := open(t, path, func(v View) { notified = append(notified, v) }).Save(want); err != nil {
		t.Fatalf("Save: %v", err)
	}

	got := open(t, path, nil).Get()
	if got.Settings != want {
		t.Errorf("Settings = %+v, want %+v", got.Settings, want)
	}
	if got.ActiveLanguage != locale.English || got.ActiveStyle != StyleClassic {
		t.Errorf("active = %q, %q, want the chosen ones", got.ActiveLanguage, got.ActiveStyle)
	}
	if len(notified) != 1 || notified[0] != got {
		t.Errorf("notified = %+v, want one call with %+v", notified, got)
	}
}

func TestConcurrentSavesNotifyInOrder(t *testing.T) {
	var last View // written under the lock of Save, read after all are done
	s := open(t, filepath.Join(t.TempDir(), "settings.json"), func(v View) { last = v })
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Go(func() {
			if err := s.Save(Settings{RestoreWindow: i%2 == 0}); err != nil {
				t.Errorf("Save: %v", err)
			}
		})
	}
	wg.Wait()
	if got := s.Get(); last != got {
		t.Errorf("last notification = %+v, want the current settings %+v", last, got)
	}
}

func TestFailedSaveKeepsCurrentSettings(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "file")
	s := open(t, filepath.Join(dir, "settings.json"), func(View) { t.Error("notified about a failed save") })
	if err := os.WriteFile(dir, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(Settings{Theme: ThemeDark}); err == nil {
		t.Error("Save returned no error")
	}
	if got := s.Get().Settings; got != defaults {
		t.Errorf("Settings = %+v, want %+v", got, defaults)
	}
}

func TestUnknownValuesFallBack(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(`{"language":"fr","style":"neon","theme":"dark","icon":"gold"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	want := defaults
	want.Theme = ThemeDark
	if got := open(t, path, nil).Get().Settings; got != want {
		t.Errorf("Settings = %+v, want %+v", got, want)
	}
}

func TestInvalidFileStartsWithDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(`{"theme":"dark","restoreWindow":3}`), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := Open(path, system, nil)
	if err == nil {
		t.Error("Open returned no error")
	}
	if got := s.Get().Settings; got != defaults {
		t.Errorf("Settings = %+v, want %+v", got, defaults)
	}
}

func TestSystemStyle(t *testing.T) {
	for goos, want := range map[string]Style{"darwin": StyleMac, "windows": StyleClassic, "linux": StyleClassic} {
		if got := SystemStyle(goos); got != want {
			t.Errorf("SystemStyle(%q) = %q, want %q", goos, got, want)
		}
	}
}
