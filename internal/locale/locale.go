// Package locale finds out which UI language the operating system asks for.
package locale

import "strings"

// Language is a UI language the app is translated into.
type Language string

const (
	German  Language = "de"
	English Language = "en"
)

// System returns the UI language that fits the operating system's preferences.
func System() Language {
	return pick(preferred())
}

// pick returns the first supported language in tags, such as "de-AT" or
// "en_US.UTF-8", or English if there is none.
func pick(tags []string) Language {
	for _, tag := range tags {
		base, _, _ := strings.Cut(strings.ReplaceAll(tag, "_", "-"), "-")
		switch lang := Language(strings.ToLower(base)); lang {
		case German, English:
			return lang
		}
	}
	return English
}
