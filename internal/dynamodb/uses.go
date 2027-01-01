package dynamodb

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"

	"github.com/aluedtke7/cloudCommander/internal/uses"
)

// isARN reports whether a value is the ARN of a table, or of its stream or index.
func isARN(value string) bool {
	return strings.HasPrefix(value, "arn:") && strings.Contains(value, ":dynamodb:") && strings.Contains(value, ":table/")
}

// namesOf returns the names of the tables in a stage. They look like any other
// text, so only those that exist count. If they cannot be read, ARNs still do. ECS
// remembers what it finds by the key, which must differ from those of other services.
func (s *Service) namesOf(ctx context.Context, stageID string) (uses.Names, error) {
	tables, err := s.Names(ctx, stageID)
	if err != nil {
		return uses.Names{Key: "table-arns", Is: isARN}, err
	}
	known := map[string]bool{}
	hash := sha256.New()
	for _, table := range tables {
		known[table] = true
		hash.Write([]byte(table + "\n"))
	}
	return uses.Names{Key: "tables-" + hex.EncodeToString(hash.Sum(nil)), Is: func(value string) bool { return known[value] || isARN(value) }}, nil
}

// Uses returns what uses a table, given its name and ARN. With fresh, it does not
// rely on what it has read a moment ago.
func (s *Service) Uses(ctx context.Context, stageID, name, arn string, fresh bool) (uses.Uses, error) {
	return s.uses.Find(ctx, stageID, fresh, func(r uses.Reference) (string, bool) {
		// What ECS hands over at the start is the name of a parameter or a secret.
		return "", !r.AtStart && (r.Value == name || r.Value == arn || strings.HasPrefix(r.Value, arn+"/"))
	})
}

// Forget makes the next request look for uses again, because the stages have
// changed and may belong to other accounts now.
//
//wails:ignore
func (s *Service) Forget() { s.uses.Forget() }
