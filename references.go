package main

import (
	"context"

	"github.com/aluedtke7/cloudCommander/internal/ecs"
	"github.com/aluedtke7/cloudCommander/internal/lambda"
	"github.com/aluedtke7/cloudCommander/internal/parameters"
)

// parameterUses lets the Parameter Store know what uses its parameters.
func parameterUses(containers *ecs.Service, functions *lambda.Service) []parameters.ReferenceSource {
	return []parameters.ReferenceSource{
		func(ctx context.Context, stageID string) ([]parameters.Reference, error) {
			found, err := containers.References(ctx, stageID, parameters.IsName)
			references := make([]parameters.Reference, 0, len(found))
			for _, r := range found {
				kind := parameters.UseService
				if r.Service == "" {
					kind = parameters.UseTask
				}
				tasks := make([]parameters.TaskStart, len(r.Tasks))
				for i, t := range r.Tasks {
					tasks[i] = parameters.TaskStart(t)
				}
				references = append(references, parameters.Reference{
					Kind: kind, ARN: r.Service, Name: r.Name, Cluster: r.Cluster, Definition: r.Definition,
					Variable: r.Variable, Value: r.Value, AtStart: r.AtStart, Tasks: tasks,
				})
			}
			return references, err
		},
		func(ctx context.Context, stageID string) ([]parameters.Reference, error) {
			found, err := functions.References(ctx, stageID, parameters.IsName)
			references := make([]parameters.Reference, 0, len(found))
			for _, r := range found {
				references = append(references, parameters.Reference{Kind: parameters.UseFunction, ARN: r.ARN, Name: r.Name, Variable: r.Variable, Value: r.Value})
			}
			return references, err
		},
	}
}
