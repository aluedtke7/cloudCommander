package locale

import "testing"

func TestPick(t *testing.T) {
	tests := []struct {
		name string
		tags []string
		want Language
	}{
		{"no preference", nil, English},
		{"region", []string{"de-AT"}, German},
		{"POSIX", []string{"de_DE.UTF-8"}, German},
		{"upper case", []string{"DE"}, German},
		{"order counts", []string{"en-GB", "de-DE"}, English},
		{"unsupported first", []string{"fr-FR", "de-DE"}, German},
		{"only unsupported", []string{"fr-FR", "C"}, English},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := pick(tt.tags); got != tt.want {
				t.Errorf("pick(%q) = %q, want %q", tt.tags, got, tt.want)
			}
		})
	}
}
