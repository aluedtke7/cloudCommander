package parameters

import (
	"context"

	"github.com/aws/aws-sdk-go-v2/aws"
)

// Pair is a parameter and its counterpart in another stage.
type Pair struct {
	Name  string `json:"name"`
	Other string `json:"other"`
}

// SameSecrets tells which secret parameters have the same value in both stages,
// by the name of the first one. A pair is missing if one of them does not exist.
// It decrypts the values, which never leave this function.
func (s *Service) SameSecrets(ctx context.Context, stageID, otherStageID string, pairs []Pair) (map[string]bool, error) {
	names, others := make([]string, len(pairs)), make([]string, len(pairs))
	for i, p := range pairs {
		names[i], others[i] = p.Name, p.Other
	}
	values, err := s.decrypt(ctx, stageID, names)
	if err != nil {
		return nil, err
	}
	otherValues, err := s.decrypt(ctx, otherStageID, others)
	if err != nil {
		return nil, err
	}
	same := map[string]bool{}
	for _, p := range pairs {
		value, found := values[p.Name]
		other, otherFound := otherValues[p.Other]
		if found && otherFound {
			same[p.Name] = value == other
		}
	}
	return same, nil
}

func (s *Service) decrypt(ctx context.Context, stageID string, names []string) (map[string]string, error) {
	client, err := s.client(stageID)
	if err != nil {
		return nil, err
	}
	found, err := read(ctx, client, names, true)
	if err != nil {
		return nil, err
	}
	values := map[string]string{}
	for _, p := range found {
		values[aws.ToString(p.Name)] = aws.ToString(p.Value)
	}
	return values, nil
}
