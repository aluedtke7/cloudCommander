package ecs

import (
	"cmp"
	"context"
	"slices"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ecs"
	"github.com/aws/aws-sdk-go-v2/service/ecs/types"
)

// RunningImage is an image that tasks run at the moment.
type RunningImage struct {
	Cluster string // ARN
	// Service is the name of the service the tasks belong to, if any.
	Service string
	// Family is the name of their task definition.
	Family string
	// Address is as the task definition has it, with a tag or digest.
	Address string
	// Digest is empty if ECS does not know it (yet).
	Digest string
	Tasks  int
}

// RunningImages returns the images that run in the clusters of a stage.
//
//wails:ignore
func (s *Service) RunningImages(ctx context.Context, stageID string) ([]RunningImage, error) {
	clusters, err := s.Clusters(ctx, stageID)
	if err != nil {
		return nil, err
	}
	c, err := s.client(stageID)
	if err != nil {
		return nil, err
	}
	tasks := map[RunningImage]int{}
	for _, cluster := range clusters {
		running, err := runningTasks(ctx, c.ecs, cluster.ARN)
		if err != nil {
			return nil, err
		}
		for _, t := range running {
			for image := range imagesOf(t) {
				tasks[image]++
			}
		}
	}
	images := make([]RunningImage, 0, len(tasks))
	for image, count := range tasks {
		image.Tasks = count
		images = append(images, image)
	}
	slices.SortFunc(images, func(a, b RunningImage) int {
		return cmp.Or(cmp.Compare(a.Cluster, b.Cluster), cmp.Compare(a.Service, b.Service), cmp.Compare(a.Family, b.Family),
			cmp.Compare(a.Address, b.Address), cmp.Compare(a.Digest, b.Digest))
	})
	return images, nil
}

func runningTasks(ctx context.Context, client ecsAPI, cluster string) ([]types.Task, error) {
	var arns []string
	pages := ecs.NewListTasksPaginator(client, &ecs.ListTasksInput{Cluster: &cluster, DesiredStatus: types.DesiredStatusRunning})
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return nil, err
		}
		arns = append(arns, page.TaskArns...)
	}
	return describeTasks(ctx, client, cluster, arns)
}

// imagesOf returns the images of a task. Several containers may share one.
func imagesOf(t types.Task) map[RunningImage]bool {
	images := map[RunningImage]bool{}
	task := newTask(t)
	for _, c := range t.Containers {
		images[RunningImage{
			Cluster: aws.ToString(t.ClusterArn), Service: task.Service, Family: task.family(),
			Address: aws.ToString(c.Image), Digest: aws.ToString(c.ImageDigest),
		}] = true
	}
	return images
}
