package secretsmanager

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strings"

	"github.com/aluedtke7/cloudCommander/internal/uses"
)

const secretsARN = ":secretsmanager:"

func isARN(value string) bool {
	return strings.HasPrefix(value, "arn:") && strings.Contains(value, secretsARN)
}

// namesOf returns the names of the secrets in a stage. They look like any other
// text, so only those that exist count, also if they are
// marked for deletion. If they cannot be read, ARNs still do.
func (s *Service) namesOf(ctx context.Context, stageID string) (uses.Names, error) {
	secrets, err := s.list(ctx, stageID, true)
	if err != nil {
		return uses.Names{Key: "arn", Is: isARN}, err
	}
	known := map[string]bool{}
	hash := sha256.New()
	for _, secret := range secrets {
		known[secret.Name] = true
		hash.Write([]byte(secret.Name + "\n"))
	}
	return uses.Names{Key: hex.EncodeToString(hash.Sum(nil)), Is: func(value string) bool { return known[value] || isARN(value) }}, nil
}

// Uses returns what uses a secret, given its name and ARN. With fresh, it does
// not rely on what it has read a moment ago.
func (s *Service) Uses(ctx context.Context, stageID, name, arn string, fresh bool) (uses.Uses, error) {
	return s.uses.Find(ctx, stageID, fresh, func(r uses.Reference) (string, bool) {
		if r.AtStart && !r.Registry && !isARN(r.Value) {
			return "", false // ECS takes a plain name for that of a parameter
		}
		return selectorIn(r.Value, name, arn)
	})
}

// Forget makes the next request look for uses again, because the stages have
// changed and may belong to other accounts now.
//
//wails:ignore
func (s *Service) Forget() { s.uses.Forget() }

// suffix is what AWS adds to the name in an ARN. It works without that too.
var suffix = regexp.MustCompile(`-[A-Za-z0-9]{6}$`)

// selectorIn reports whether a value stands for a secret, and which version it
// asks for, unless that is the current one. In a task definition, three parts may
// follow the ARN: a key in the secret, a label of the version, and its ID.
func selectorIn(value, name, arn string) (selector string, ok bool) {
	if name != "" && value == name {
		return "", true
	}
	for _, known := range []string{arn, suffix.ReplaceAllString(arn, "")} {
		rest, found := strings.CutPrefix(value, known)
		if known == "" || !found || rest != "" && !strings.HasPrefix(rest, ":") {
			continue
		}
		parts := append(strings.Split(rest, ":"), "", "", "")
		stage, id := parts[2], parts[3]
		if id != "" {
			return id, true
		}
		if stage == StageCurrent {
			stage = ""
		}
		return stage, true
	}
	return "", false
}
