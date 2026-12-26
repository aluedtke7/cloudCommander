package ecs

import (
	"context"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ecs"
	"github.com/aws/aws-sdk-go-v2/service/ecs/types"
)

// LogProblem says why the logs of a container cannot be shown.
type LogProblem string

const (
	LogsNotConfigured LogProblem = "none"
	LogsElsewhere     LogProblem = "driver" // another driver than awslogs
	// LogsWithoutPrefix have a stream that is named after an ID of the container
	// engine, which ECS does not tell.
	LogsWithoutPrefix LogProblem = "prefix"
)

// TaskRef names a task. It is enough to find its logs, also long after ECS has
// forgotten the task itself.
type TaskRef struct {
	ARN        string `json:"arn"`
	Definition string `json:"definition"` // ARN, or family:revision
}

// LogSource is where a container of a task writes its output.
type LogSource struct {
	Task      string     `json:"task"` // ARN
	Container string     `json:"container"`
	Region    string     `json:"region"`
	Group     string     `json:"group"`
	Stream    string     `json:"stream"`
	Problem   LogProblem `json:"problem"`
}

// LogSources returns the log streams of tasks, one for every container.
func (s *Service) LogSources(ctx context.Context, stageID string, tasks []TaskRef) ([]LogSource, error) {
	c, err := s.client(stageID)
	if err != nil {
		return nil, err
	}
	sources := []LogSource{}
	for _, task := range tasks {
		definition, err := s.definition(ctx, c.ecs, stageID, task.Definition)
		if err != nil {
			return nil, err
		}
		for _, container := range definition.ContainerDefinitions {
			sources = append(sources, logSource(task.ARN, container))
		}
	}
	return sources, nil
}

func logSource(task string, c types.ContainerDefinition) LogSource {
	source := LogSource{Task: task, Container: aws.ToString(c.Name)}
	if c.LogConfiguration == nil {
		source.Problem = LogsNotConfigured
		return source
	}
	options := c.LogConfiguration.Options
	source.Region, source.Group = options["awslogs-region"], options["awslogs-group"]
	switch prefix := options["awslogs-stream-prefix"]; {
	case c.LogConfiguration.LogDriver != types.LogDriverAwslogs:
		source.Problem = LogsElsewhere
	case source.Group == "":
		source.Problem = LogsNotConfigured
	case prefix == "":
		source.Problem = LogsWithoutPrefix
	default:
		source.Stream = prefix + "/" + source.Container + "/" + afterSlash(task)
	}
	return source
}

func (s *Service) definition(ctx context.Context, client ecsAPI, stageID, name string) (*types.TaskDefinition, error) {
	key := stageID + "|" + afterSlash(name)
	s.mu.Lock()
	known := s.definitions[key]
	s.mu.Unlock()
	if known != nil {
		return known, nil
	}
	out, err := client.DescribeTaskDefinition(ctx, &ecs.DescribeTaskDefinitionInput{TaskDefinition: &name})
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.definitions) >= maxCached {
		clear(s.definitions)
	}
	s.definitions[key] = out.TaskDefinition
	return out.TaskDefinition, nil
}
