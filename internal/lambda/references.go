package lambda

import (
	"context"
	"maps"
	"slices"

	"github.com/aws/aws-sdk-go-v2/aws"
)

// Reference is an environment variable of a function with the name of a setting
// that is stored elsewhere.
type Reference struct {
	ARN      string // of the function
	Name     string // of the function
	Variable string
	Value    string
}

// References returns the variables of the functions in a stage for which named is
// true. It keeps no others, as they may contain secrets.
//
//wails:ignore
func (s *Service) References(ctx context.Context, stageID string, named func(value string) bool) ([]Reference, error) {
	c, err := s.client(stageID)
	if err != nil {
		return nil, err
	}
	functions, err := configurations(ctx, c.lambda)
	if err != nil {
		return nil, err
	}
	var found []Reference
	for _, f := range functions {
		if f.Environment == nil {
			continue
		}
		for _, variable := range slices.Sorted(maps.Keys(f.Environment.Variables)) {
			if value := f.Environment.Variables[variable]; named(value) {
				found = append(found, Reference{ARN: aws.ToString(f.FunctionArn), Name: aws.ToString(f.FunctionName), Variable: variable, Value: value})
			}
		}
	}
	return found, nil
}
