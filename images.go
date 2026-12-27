package main

import (
	"cmp"
	"context"

	"github.com/aluedtke7/cloudCommander/internal/ecr"
	"github.com/aluedtke7/cloudCommander/internal/ecs"
	"github.com/aluedtke7/cloudCommander/internal/lambda"
)

// imageUses lets ECR know what runs its images.
func imageUses(containers *ecs.Service, functions *lambda.Service) []ecr.UseSource {
	return []ecr.UseSource{
		func(ctx context.Context, stageID string) ([]ecr.Use, error) {
			images, err := containers.RunningImages(ctx, stageID)
			uses := make([]ecr.Use, 0, len(images))
			for _, i := range images {
				kind := ecr.UseService
				if i.Service == "" {
					kind = ecr.UseTask
				}
				uses = append(uses, ecr.Use{Kind: kind, Name: cmp.Or(i.Service, i.Family), Cluster: i.Cluster, Tasks: i.Tasks, Address: i.Address, Digest: i.Digest})
			}
			return uses, err
		},
		func(ctx context.Context, stageID string) ([]ecr.Use, error) {
			images, err := functions.Images(ctx, stageID)
			uses := make([]ecr.Use, 0, len(images))
			for _, i := range images {
				uses = append(uses, ecr.Use{Kind: ecr.UseFunction, Name: i.Name, ARN: i.ARN, Aliases: i.Aliases, Address: i.Address, Digest: i.Digest})
			}
			return uses, err
		},
	}
}
