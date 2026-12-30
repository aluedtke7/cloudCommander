package parameters

import (
	"context"
	"strings"

	"github.com/aluedtke7/cloudCommander/internal/uses"
)

const ssmARN = ":ssm:"

// isName reports whether a value looks like the name of a parameter. A name
// without a path looks like anything else, so it does not count.
func isName(value string) bool {
	return strings.HasPrefix(value, "/") || strings.HasPrefix(value, "arn:") && strings.Contains(value, ssmARN)
}

func namesOf(context.Context, string) (uses.Names, error) {
	return uses.Names{Key: "parameters", Is: isName}, nil
}

// Uses returns what uses a parameter, given its name and ARN. With fresh, it does
// not rely on what it has read a moment ago.
func (s *Service) Uses(ctx context.Context, stageID, name, arn string, fresh bool) (uses.Uses, error) {
	return s.uses.Find(ctx, stageID, fresh, func(r uses.Reference) (string, bool) {
		if r.Registry {
			return "", false // the login of a registry is always a secret
		}
		return selectorIn(r.Value, name, arn)
	})
}

// Forget makes the next request look for uses again, because the stages have
// changed and may belong to other accounts now.
//
//wails:ignore
func (s *Service) Forget() { s.uses.Forget() }

// selectorIn reports whether a value stands for a parameter, and which version or
// label it asks for. Names cannot contain a colon.
func selectorIn(value, name, arn string) (selector string, ok bool) {
	for _, known := range []string{name, arn} {
		rest, found := strings.CutPrefix(value, known)
		if !found || known == "" {
			continue
		}
		if rest == "" {
			return "", true
		}
		if selector, found := strings.CutPrefix(rest, ":"); found {
			return selector, true
		}
	}
	return "", false
}
