package ecs

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ecs"
	"github.com/aws/aws-sdk-go-v2/service/ecs/types"
)

// Families lists the names of the task definitions in a stage that have an
// active revision.
func (s *Service) Families(ctx context.Context, stageID string) ([]string, error) {
	c, err := s.client(stageID)
	if err != nil {
		return nil, err
	}
	names := []string{}
	pages := ecs.NewListTaskDefinitionFamiliesPaginator(c.ecs, &ecs.ListTaskDefinitionFamiliesInput{Status: types.TaskDefinitionFamilyStatusActive, MaxResults: aws.Int32(100)})
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return nil, err
		}
		names = append(names, page.Families...)
	}
	slices.SortFunc(names, func(a, b string) int { return cmp.Or(compareNames(a, b), cmp.Compare(a, b)) })
	return names, nil
}

// Definition is a revision of a task definition. It leaves out the environment
// variables, because they often contain secrets.
type Definition struct {
	Name         string     `json:"name"` // family:revision
	Family       string     `json:"family"`
	Revision     int        `json:"revision"`
	Registered   *time.Time `json:"registered"`
	RegisteredBy string     `json:"registeredBy"` // ARN
	CPU          string     `json:"cpu"`          // units, 1024 are a vCPU
	Memory       string     `json:"memory"`       // MiB
	NetworkMode  string     `json:"networkMode"`
	// LaunchTypes are those it was checked for, such as FARGATE.
	LaunchTypes []string `json:"launchTypes"`
	// Platform is the operating system and the architecture, if they are set.
	Platform string `json:"platform"`
	// The roles are ARNs. The containers use the task role, ECS the execution role.
	TaskRole      string          `json:"taskRole"`
	ExecutionRole string          `json:"executionRole"`
	Containers    []ContainerSpec `json:"containers"`
}

// ContainerSpec is a container as a task definition describes it.
type ContainerSpec struct {
	Name  string `json:"name"`
	Image string `json:"image"`
	// Essential is true if the task ends together with the container.
	Essential bool     `json:"essential"`
	Ports     []string `json:"ports"` // such as "8080/tcp"
	// LogGroup is empty if the log is not in CloudWatch.
	LogGroup string `json:"logGroup"`
}

// Definition returns a revision of a task definition, given as family:revision,
// or the latest active one, given only the family.
func (s *Service) Definition(ctx context.Context, stageID, name string) (Definition, error) {
	c, err := s.client(stageID)
	if err != nil {
		return Definition{}, err
	}
	// The latest revision may be another one soon, and nothing here needs the variables. So this remembers neither.
	out, err := c.ecs.DescribeTaskDefinition(ctx, &ecs.DescribeTaskDefinitionInput{TaskDefinition: &name})
	if err != nil {
		return Definition{}, err
	}
	return newDefinition(out.TaskDefinition), nil
}

// DefinitionJSON returns a revision of a task definition as JSON with the names
// that AWS uses, given as for Definition. It has the environment variables too,
// so nothing of it is remembered.
func (s *Service) DefinitionJSON(ctx context.Context, stageID, name string) (string, error) {
	c, err := s.client(stageID)
	if err != nil {
		return "", err
	}
	out, err := c.ecs.DescribeTaskDefinition(ctx, &ecs.DescribeTaskDefinitionInput{TaskDefinition: &name})
	if err != nil {
		return "", err
	}
	content, err := json.Marshal(plain(reflect.ValueOf(out.TaskDefinition)))
	return string(content), err
}

func newDefinition(d *types.TaskDefinition) Definition {
	definition := Definition{
		Name: afterSlash(aws.ToString(d.TaskDefinitionArn)), Family: aws.ToString(d.Family), Revision: int(d.Revision),
		Registered: d.RegisteredAt, RegisteredBy: aws.ToString(d.RegisteredBy), CPU: aws.ToString(d.Cpu), Memory: aws.ToString(d.Memory),
		NetworkMode: string(d.NetworkMode), LaunchTypes: []string{}, TaskRole: aws.ToString(d.TaskRoleArn), ExecutionRole: aws.ToString(d.ExecutionRoleArn),
		Containers: []ContainerSpec{},
	}
	for _, t := range d.RequiresCompatibilities {
		definition.LaunchTypes = append(definition.LaunchTypes, string(t))
	}
	if p := d.RuntimePlatform; p != nil {
		definition.Platform = string(p.OperatingSystemFamily)
		if p.CpuArchitecture != "" {
			definition.Platform += " " + string(p.CpuArchitecture)
		}
	}
	for _, c := range d.ContainerDefinitions {
		container := ContainerSpec{
			Name: aws.ToString(c.Name), Image: aws.ToString(c.Image), Essential: c.Essential == nil || *c.Essential,
			Ports: []string{}, LogGroup: logSource("", c).Group,
		}
		for _, p := range c.PortMappings {
			container.Ports = append(container.Ports, portText(p))
		}
		definition.Containers = append(definition.Containers, container)
	}
	return definition
}

func portText(p types.PortMapping) string {
	port := aws.ToString(p.ContainerPortRange)
	if p.ContainerPort != nil {
		port = fmt.Sprint(*p.ContainerPort)
	}
	return port + "/" + cmp.Or(string(p.Protocol), "tcp")
}

// DefinitionUse is a service, or tasks without one, with the revision of a task
// definition they use. During a deployment, a service uses several.
type DefinitionUse struct {
	Definition string `json:"definition"` // family:revision
	Cluster    string `json:"cluster"`    // ARN
	// Service is the ARN of the service, or empty for tasks without one.
	Service string `json:"service"`
	Name    string `json:"name"` // of the service, or else the family
	Tasks   int    `json:"tasks"`
}

// usesLifetime is how long uses are remembered. The user may look at one task
// definition after the other.
const usesLifetime = time.Minute

// DefinitionUses returns what uses the task definitions of a stage at the moment.
// What starts tasks later, such as a state machine, is not known to ECS. With
// fresh, it does not rely on what it has read a moment ago.
func (s *Service) DefinitionUses(ctx context.Context, stageID string, fresh bool) ([]DefinitionUse, error) {
	since := time.Now()
	if !fresh {
		since = since.Add(-usesLifetime)
	}
	return s.uses.Get(ctx, stageID, since, func() ([]DefinitionUse, error) { return s.definitionUses(ctx, stageID) })
}

func (s *Service) definitionUses(ctx context.Context, stageID string) ([]DefinitionUse, error) {
	clusters, err := s.Clusters(ctx, stageID)
	if err != nil {
		return nil, err
	}
	c, err := s.client(stageID)
	if err != nil {
		return nil, err
	}
	uses := []DefinitionUse{}
	for _, cluster := range clusters {
		users, err := usersOf(ctx, c.ecs, cluster.ARN)
		if err != nil {
			return nil, err
		}
		for u, tasks := range users {
			uses = append(uses, DefinitionUse{Definition: u.definition, Cluster: cluster.ARN, Service: u.service, Name: u.name, Tasks: len(tasks)})
		}
	}
	slices.SortFunc(uses, func(a, b DefinitionUse) int {
		return cmp.Or(compareNames(a.Name, b.Name), cmp.Compare(a.Cluster, b.Cluster), cmp.Compare(a.Service, b.Service), cmp.Compare(a.Definition, b.Definition))
	})
	return uses, nil
}

// Forget makes the next request read the uses again, because the stages have
// changed and may belong to other accounts now.
//
//wails:ignore
func (s *Service) Forget() { s.uses.Forget() }
