package locale

import (
	"os"
	"strings"
)

// preferred follows the lookup order of gettext.
func preferred() []string {
	tags := strings.Split(os.Getenv("LANGUAGE"), ":")
	for _, name := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if value := os.Getenv(name); value != "" {
			return append(tags, value)
		}
	}
	return tags
}
