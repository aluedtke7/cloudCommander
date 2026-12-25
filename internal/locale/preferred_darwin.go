package locale

import (
	"os/exec"
	"strings"
)

// preferred reads the language list of System Settings. The output is a
// property list such as ("de-DE", "en-DE"), one entry per line.
func preferred() []string {
	out, err := exec.Command("/usr/bin/defaults", "read", "-g", "AppleLanguages").Output()
	if err != nil {
		return nil
	}
	return strings.FieldsFunc(string(out), func(r rune) bool {
		return strings.ContainsRune("()\", \n", r)
	})
}
