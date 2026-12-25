// Package settings holds the user's preferences and keeps them on disk.
package settings

import (
	"sync"

	"github.com/aluedtke7/cloudCommander/internal/jsonfile"
	"github.com/aluedtke7/cloudCommander/internal/locale"
)

// Language is the UI language the user asked for.
type Language string

const (
	LanguageSystem  Language = "system"
	LanguageGerman  Language = "de"
	LanguageEnglish Language = "en"
)

// Style is the look of windows and controls.
type Style string

const (
	StyleSystem  Style = "system"
	StyleMac     Style = "macos"
	StyleClassic Style = "classic"
)

// Theme is the colour scheme.
type Theme string

const (
	ThemeSystem Theme = "system"
	ThemeLight  Theme = "light"
	ThemeDark   Theme = "dark"
)

// Icon is the look of the app icon while the app runs.
type Icon string

const (
	IconGlass Icon = "glass"
	IconFlat  Icon = "flat"
	IconNeon  Icon = "neon"
)

// Settings are the preferences as the user chose them.
type Settings struct {
	Language Language `json:"language"`
	Style    Style    `json:"style"`
	Theme    Theme    `json:"theme"`
	Icon     Icon     `json:"icon"`
	// RestoreWindow opens the main window where it was closed.
	RestoreWindow bool `json:"restoreWindow"`
	// CheckForUpdates looks for new versions on start and every few hours.
	CheckForUpdates bool `json:"checkForUpdates"`
	// RenewSignIns opens the browser on start if a sign-in has expired.
	RenewSignIns bool `json:"renewSignIns"`
}

// View is what the frontend needs: the preferences plus what "system" means on
// this computer.
type View struct {
	Settings       Settings        `json:"settings"`
	ActiveLanguage locale.Language `json:"activeLanguage"`
	ActiveStyle    Style           `json:"activeStyle"`
	SystemLanguage locale.Language `json:"systemLanguage"`
	SystemStyle    Style           `json:"systemStyle"`
}

// System describes the defaults of the computer the app runs on.
type System struct {
	Language locale.Language
	Style    Style
}

// SystemStyle returns the style that fits the operating system goos.
func SystemStyle(goos string) Style {
	if goos == "darwin" {
		return StyleMac
	}
	return StyleClassic
}

// Service gives the frontend access to the settings.
type Service struct {
	path     string
	system   System
	onChange func(View)

	saving  sync.Mutex // keeps notifications in the order of the saves
	mu      sync.Mutex // guards current
	current Settings
}

// Open reads the settings from path. The returned service is usable even if err
// is not nil; it then starts with the defaults.
func Open(path string, system System, onChange func(View)) (*Service, error) {
	s := Settings{RestoreWindow: true, CheckForUpdates: true}
	err := jsonfile.Read(path, &s)
	if err != nil {
		s = Settings{RestoreWindow: true, CheckForUpdates: true}
	}
	return &Service{path: path, system: system, onChange: onChange, current: s.normalised()}, err
}

// Get returns the current settings.
func (s *Service) Get() View {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.view()
}

// Save stores next and tells all windows about it.
func (s *Service) Save(next Settings) error {
	s.saving.Lock()
	defer s.saving.Unlock()
	next = next.normalised()
	if err := jsonfile.Write(s.path, next); err != nil {
		return err
	}
	s.mu.Lock()
	s.current = next
	view := s.view()
	s.mu.Unlock()
	s.onChange(view)
	return nil
}

func (s *Service) view() View {
	v := View{
		Settings:       s.current,
		ActiveLanguage: s.system.Language,
		ActiveStyle:    s.system.Style,
		SystemLanguage: s.system.Language,
		SystemStyle:    s.system.Style,
	}
	if s.current.Language != LanguageSystem {
		v.ActiveLanguage = locale.Language(s.current.Language)
	}
	if s.current.Style != StyleSystem {
		v.ActiveStyle = s.current.Style
	}
	return v
}

// normalised replaces unknown values, for example from a newer version of the
// app or a file edited by hand, with the defaults.
func (s Settings) normalised() Settings {
	switch s.Language {
	case LanguageGerman, LanguageEnglish:
	default:
		s.Language = LanguageSystem
	}
	switch s.Style {
	case StyleMac, StyleClassic:
	default:
		s.Style = StyleSystem
	}
	switch s.Theme {
	case ThemeLight, ThemeDark:
	default:
		s.Theme = ThemeSystem
	}
	switch s.Icon {
	case IconFlat, IconNeon:
	default:
		s.Icon = IconGlass
	}
	return s
}
