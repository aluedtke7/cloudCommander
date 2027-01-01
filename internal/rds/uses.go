package rds

import (
	"context"
	"regexp"
	"slices"
	"strings"

	"github.com/aluedtke7/cloudCommander/internal/uses"
)

var (
	// hostName matches the endpoints of databases, clusters and proxies. In China, the
	// region stands behind rds.
	hostName = regexp.MustCompile(`(?i)[a-z0-9-]+(?:\.[a-z0-9-]+)*\.rds\.(?:[a-z0-9-]+\.)?amazonaws\.com(?:\.cn)?`)
	// secretName matches the ARN of a secret, and the names of those that RDS manages.
	secretName = regexp.MustCompile(`^(?:arn:[\w-]+:secretsmanager:\S+|rds!\S+)$`)
	// secretSuffix is what AWS adds to the name of a secret in its ARN.
	secretSuffix = regexp.MustCompile(`-[A-Za-z0-9]{6}$`)
)

// partOf returns what a value tells about databases: the endpoints in it, or the
// secret it names. An address may have a password in it, which must not be kept.
func partOf(value string) string {
	if secretName.MatchString(value) {
		return value
	}
	return strings.ToLower(strings.Join(hostName.FindAllString(value, -1), " "))
}

func namesOf(context.Context, string) (uses.Names, error) {
	return uses.Names{Key: "databases", Part: partOf}, nil
}

// Uses returns what uses a database, given the host names that lead to it and the
// ARN of the secret with its password, which may be empty. With fresh, it does not
// rely on what it has read a moment ago.
func (s *Service) Uses(ctx context.Context, stageID string, hosts []string, secret string, fresh bool) (uses.Uses, error) {
	found, err := s.uses.Find(ctx, stageID, fresh, func(r uses.Reference) (string, bool) {
		if isSecret(r, secret) {
			return "", true
		}
		return "", !r.AtStart && slices.ContainsFunc(strings.Fields(r.Value), func(host string) bool { return slices.Contains(hosts, host) })
	})
	found.Uses = merged(found.Uses)
	return found, err
}

// isSecret reports whether a reference stands for a secret. In a task definition, a
// key and a version may follow the ARN.
func isSecret(r uses.Reference, arn string) bool {
	if arn == "" {
		return false
	}
	short := secretSuffix.ReplaceAllString(arn, "")
	if r.Value == arn || r.Value == short || strings.HasPrefix(r.Value, arn+":") || strings.HasPrefix(r.Value, short+":") {
		return true
	}
	// ECS takes a plain name for that of a parameter.
	return !r.AtStart && r.Value == short[strings.LastIndex(short, ":")+1:]
}

// merged joins the entries of a service that knows both the endpoint and the
// secret. Only the latter is handed over when a task starts, which does not matter
// here.
func merged(all []uses.Use) []uses.Use {
	found := []uses.Use{}
	for _, use := range all {
		use.AtStart = false
		i := slices.IndexFunc(found, func(u uses.Use) bool {
			return u.Kind == use.Kind && u.ARN == use.ARN && u.Name == use.Name && u.Cluster == use.Cluster
		})
		if i < 0 {
			found = append(found, use)
			continue
		}
		variables := append(slices.Clone(found[i].Variables), use.Variables...)
		slices.Sort(variables)
		found[i].Variables = slices.Compact(variables)
	}
	return found
}

// Forget makes the next request look for uses again, because the stages have
// changed and may belong to other accounts now.
//
//wails:ignore
func (s *Service) Forget() { s.uses.Forget() }
