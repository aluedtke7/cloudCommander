package signin

import (
	"context"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/aws/aws-sdk-go-v2/config"
)

// Profile is a named profile in ~/.aws.
type Profile struct {
	Name string `json:"name"`
	// Region is empty if the profile does not set one.
	Region string `json:"region"`
	// MFA is true if the profile needs a code.
	MFA bool `json:"mfa"`
}

func needsMFA(p *config.SharedConfig) bool {
	return p != nil && (p.MFASerial != "" || needsMFA(p.Source))
}

// Profiles lists the profiles in ~/.aws. The files are only read.
func (s *Service) Profiles(ctx context.Context) ([]Profile, error) {
	names := map[string]bool{}
	add := func(files []string, name func(section string) (string, bool)) error {
		for _, file := range files {
			data, err := os.ReadFile(file)
			if os.IsNotExist(err) {
				continue
			}
			if err != nil {
				return err
			}
			for _, section := range sections(string(data)) {
				if n, ok := name(section); ok {
					names[n] = true
				}
			}
		}
		return nil
	}
	configFiles, credentialsFiles := profileFiles()
	if err := add(configFiles, func(section string) (string, bool) {
		if section == "default" {
			return section, true
		}
		// Other sections, like "sso-session x", are no profiles.
		kind, name, _ := strings.Cut(section, " ")
		return strings.TrimSpace(name), kind == "profile" && name != ""
	}); err != nil {
		return nil, err
	}
	if err := add(credentialsFiles, func(section string) (string, bool) { return section, section != "" }); err != nil {
		return nil, err
	}
	profiles := []Profile{}
	for _, name := range slices.Sorted(maps.Keys(names)) {
		// A profile with an error is listed, using it shows what is wrong.
		p, _ := loadProfile(ctx, name)
		profiles = append(profiles, Profile{Name: name, Region: p.Region, MFA: needsMFA(&p)})
	}
	return profiles, nil
}

// sections returns the names in the [section] headers of an INI file.
func sections(data string) []string {
	var names []string
	for line := range strings.Lines(data) {
		line = strings.TrimSpace(line)
		if name, ok := strings.CutPrefix(line, "["); ok {
			if name, _, ok = strings.Cut(name, "]"); ok {
				names = append(names, strings.Join(strings.Fields(name), " "))
			}
		}
	}
	return names
}
