package elasticache

import (
	"context"
	"regexp"

	"github.com/aluedtke7/cloudCommander/internal/uses"
)

// hostName matches the endpoints of caches and of their nodes.
var hostName = regexp.MustCompile(`(?i)[a-z0-9-]+(?:\.[a-z0-9-]+)*\.cache\.amazonaws\.com(?:\.cn)?`)

func namesOf(context.Context, string) (uses.Names, error) {
	return uses.Names{Key: "caches", Part: func(value string) string { return uses.HostsIn(value, hostName) }}, nil
}

// Uses returns what uses a cache, given the host names that lead to it. With fresh,
// it does not rely on what it has read a moment ago.
func (s *Service) Uses(ctx context.Context, stageID string, hosts []string, fresh bool) (uses.Uses, error) {
	return s.uses.Find(ctx, stageID, fresh, func(r uses.Reference) (string, bool) { return "", r.HasHost(hosts) })
}

// Forget makes the next request look for uses again, because the stages have
// changed and may belong to other accounts now.
//
//wails:ignore
func (s *Service) Forget() { s.uses.Forget() }
