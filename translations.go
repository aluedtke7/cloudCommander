package main

import (
	"embed"
	"encoding/json"
	"fmt"

	"github.com/aluedtke7/cloudCommander/internal/locale"
)

// The frontend uses the same files, so that menus and pages share one
// translation.
//
//go:embed frontend/src/locales/*.json
var localeFiles embed.FS

// messages maps translation keys to text.
type messages map[string]string

func loadMessages(lang locale.Language) (messages, error) {
	data, err := localeFiles.ReadFile(fmt.Sprintf("frontend/src/locales/%s.json", lang))
	if err != nil {
		return nil, err
	}
	var m messages
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("translation %s: %w", lang, err)
	}
	return m, nil
}
