package lambda

import (
	"context"
	"maps"
	"slices"

	"github.com/aws/aws-sdk-go-v2/aws"

	"github.com/aluedtke7/cloudCommander/internal/uses"
)

// References returns the variables of the functions in a stage with one of the
// names. It keeps no others, as they may contain secrets.
//
//wails:ignore
func (s *Service) References(ctx context.Context, stageID string, names uses.Names) ([]uses.Reference, error) {
	c, err := s.client(stageID)
	if err != nil {
		return nil, err
	}
	functions, err := configurations(ctx, c.lambda)
	if err != nil {
		return nil, err
	}
	var found []uses.Reference
	for _, f := range functions {
		if f.Environment == nil {
			continue
		}
		for _, variable := range slices.Sorted(maps.Keys(f.Environment.Variables)) {
			if value, ok := names.Find(f.Environment.Variables[variable]); ok {
				found = append(found, uses.Reference{Kind: uses.Function, ARN: aws.ToString(f.FunctionArn), Name: aws.ToString(f.FunctionName), Variable: variable, Value: value})
			}
		}
	}
	return found, nil
}
