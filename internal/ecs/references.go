package ecs

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ecs"
	"github.com/aws/aws-sdk-go-v2/service/ecs/types"
)

// Reference is a setting that containers get from the Parameter Store or the
// Secrets Manager.
type Reference struct {
	Cluster string // ARN
	// Service is the ARN of the service, or empty for tasks without one.
	Service string
	// Name is that of the service, or else of the task definition.
	Name string
	// Definition is the task definition with its revision.
	Definition string
	// Variable is what the containers call it. It is empty for the settings of
	// their log.
	Variable string
	// Value is the ARN or the name of the setting, as the task definition has it.
	Value string
	// AtStart is true if ECS hands over the setting when a task starts. Otherwise
	// the containers only know what it is called, and read it whenever they like.
	AtStart bool
	// Tasks are those that run at the moment.
	Tasks []TaskStart
}

// TaskStart is when a task was started.
type TaskStart struct {
	Created time.Time
	// Started is nil until all containers run.
	Started *time.Time
}

// References returns the settings that the services and running tasks of a stage
// refer to. Of the variables, it only keeps those for which named is true, as
// others may contain secrets. It remembers them, so named must always be the same.
//
//wails:ignore
func (s *Service) References(ctx context.Context, stageID string, named func(value string) bool) ([]Reference, error) {
	clusters, err := s.Clusters(ctx, stageID)
	if err != nil {
		return nil, err
	}
	c, err := s.client(stageID)
	if err != nil {
		return nil, err
	}
	var found []Reference
	for _, cluster := range clusters {
		users, err := usersOf(ctx, c.ecs, cluster.ARN)
		if err != nil {
			return nil, err
		}
		settings, err := s.settingsOf(ctx, c.ecs, cluster.ARN, users, named)
		if err != nil {
			return nil, err
		}
		for u, tasks := range users {
			for _, setting := range settings[u.definition] {
				found = append(found, Reference{
					Cluster: cluster.ARN, Service: u.service, Name: u.name, Definition: u.definition,
					Variable: setting.variable, Value: setting.value, AtStart: setting.atStart, Tasks: tasks,
				})
			}
		}
	}
	slices.SortFunc(found, func(a, b Reference) int {
		return cmp.Or(compareNames(a.Name, b.Name), cmp.Compare(a.Cluster, b.Cluster), cmp.Compare(a.Service, b.Service),
			cmp.Compare(a.Variable, b.Variable), cmp.Compare(a.Value, b.Value), compareStarts(a.Tasks, b.Tasks))
	})
	return found, nil
}

func compareStarts(a, b []TaskStart) int {
	return slices.CompareFunc(a, b, func(a, b TaskStart) int { return a.Created.Compare(b.Created) })
}

// user is what uses a revision of a task definition. During a deployment, a
// service uses several.
type user struct{ service, name, definition string }

// usersOf returns the services of a cluster, also those without tasks, and the
// tasks without a service.
func usersOf(ctx context.Context, client ecsAPI, cluster string) (map[user][]TaskStart, error) {
	known, err := services(ctx, client, cluster)
	if err != nil {
		return nil, err
	}
	users, arns := map[user][]TaskStart{}, map[string]string{}
	for _, s := range known {
		users[user{s.ARN, s.Name, s.Definition}] = nil
		arns[s.Name] = s.ARN
	}
	running, err := runningTasks(ctx, client, cluster)
	if err != nil {
		return nil, err
	}
	for _, t := range running {
		task := newTask(t)
		u := user{arns[task.Service], cmp.Or(task.Service, task.family()), task.Definition}
		users[u] = append(users[u], TaskStart{Created: task.Created, Started: task.Started})
	}
	return users, nil
}

type setting struct {
	variable, value string
	atStart         bool
}

// settingsOf returns the settings by revision of a task definition.
func (s *Service) settingsOf(ctx context.Context, client ecsAPI, cluster string, users map[user][]TaskStart, named func(string) bool) (map[string][]setting, error) {
	var definitions []string
	for u := range users {
		definitions = append(definitions, u.definition)
	}
	slices.Sort(definitions)
	definitions = slices.Compact(definitions)
	results := make([][]setting, len(definitions))
	jobs := make([]func(context.Context) error, len(definitions))
	for i, name := range definitions {
		jobs[i] = func(ctx context.Context) (err error) {
			results[i], err = s.settingsFrom(ctx, client, cluster, name, named)
			return err
		}
	}
	if err := together(ctx, jobs...); err != nil {
		return nil, err
	}
	settings := map[string][]setting{}
	for i, name := range definitions {
		settings[name] = results[i]
	}
	return settings, nil
}

// settingsFrom returns the settings in a task definition. It remembers only them,
// not the whole definition, which may contain secrets.
func (s *Service) settingsFrom(ctx context.Context, client ecsAPI, cluster, name string, named func(string) bool) ([]setting, error) {
	key := cluster + "|" + name // the cluster tells the account and the region
	s.mu.Lock()
	known, ok := s.settings[key]
	s.mu.Unlock()
	if ok {
		return known, nil
	}
	out, err := client.DescribeTaskDefinition(ctx, &ecs.DescribeTaskDefinitionInput{TaskDefinition: &name})
	if err != nil {
		return nil, err
	}
	var found []setting
	if out.TaskDefinition != nil {
		found = settingsIn(out.TaskDefinition, named)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.settings) >= maxCached {
		clear(s.settings)
	}
	s.settings[key] = found
	return found, nil
}

func settingsIn(d *types.TaskDefinition, named func(string) bool) []setting {
	var found []setting
	for _, c := range d.ContainerDefinitions {
		for _, secret := range c.Secrets {
			found = append(found, setting{aws.ToString(secret.Name), aws.ToString(secret.ValueFrom), true})
		}
		if c.LogConfiguration != nil {
			for _, secret := range c.LogConfiguration.SecretOptions {
				found = append(found, setting{"", aws.ToString(secret.ValueFrom), true})
			}
		}
		for _, variable := range c.Environment {
			if value := aws.ToString(variable.Value); named(value) {
				found = append(found, setting{aws.ToString(variable.Name), value, false})
			}
		}
	}
	slices.SortFunc(found, func(a, b setting) int {
		return cmp.Or(strings.Compare(a.variable, b.variable), strings.Compare(a.value, b.value))
	})
	return slices.Compact(found) // several containers may have the same
}
