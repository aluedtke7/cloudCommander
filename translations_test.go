package main

import (
	"maps"
	"slices"
	"testing"

	"github.com/aluedtke7/cloudCommander/internal/locale"
)

func TestTranslationsAreComplete(t *testing.T) {
	keys := map[locale.Language][]string{}
	for _, lang := range []locale.Language{locale.English, locale.German} {
		m, err := loadMessages(lang)
		if err != nil {
			t.Fatal(err)
		}
		for key, text := range m {
			if text == "" {
				t.Errorf("%s: %q is empty", lang, key)
			}
		}
		keys[lang] = slices.Sorted(maps.Keys(m))
	}
	if !slices.Equal(keys[locale.English], keys[locale.German]) {
		t.Errorf("languages have different keys:\nen %q\nde %q", keys[locale.English], keys[locale.German])
	}
}
