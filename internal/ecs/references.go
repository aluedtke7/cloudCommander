package ecs

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ecs"
	"github.com/aws/aws-sdk-go-v2/service/ecs/types"

	"github.com/aluedtke7/cloudCommander/internal/uses"
)

// References returns the settings that the services and running tasks of a stage
// refer to, and the variables with one of the names.
//
//wails:ignore
func (s *Service) References(ctx context.Context, stageID string, names uses.Names) ([]uses.Reference, error) {
	clusters, err := s.Clusters(ctx, stageID)
	if err != nil {
		return nil, err
	}
	c, err := s.client(stageID)
	if err != nil {
		return nil, err
	}
	var found []uses.Reference
	for _, cluster := range clusters {
		users, err := usersOf(ctx, c.ecs, cluster.ARN)
		if err != nil {
			return nil, err
		}
		settings, err := s.settingsOf(ctx, c.ecs, cluster.ARN, users, names)
		if err != nil {
			return nil, err
		}
		for u, tasks := range users {
			for _, setting := range settings[u.definition] {
				kind := uses.Service
				if u.service == "" {
					kind = uses.Task
				}
				found = append(found, uses.Reference{
					Kind: kind, ARN: u.service, Name: u.name, Cluster: cluster.ARN, Definition: u.definition,
					Variable: setting.variable, Value: setting.value, AtStart: setting.atStart, Registry: setting.registry, Tasks: tasks,
				})
			}
		}
	}
	slices.SortFunc(found, func(a, b uses.Reference) int {
		return cmp.Or(compareNames(a.Name, b.Name), cmp.Compare(a.Cluster, b.Cluster), cmp.Compare(a.ARN, b.ARN),
			cmp.Compare(a.Variable, b.Variable), cmp.Compare(a.Value, b.Value), compareStarts(a.Tasks, b.Tasks))
	})
	return found, nil
}

func compareStarts(a, b []uses.TaskStart) int {
	return slices.CompareFunc(a, b, func(a, b uses.TaskStart) int { return a.Created.Compare(b.Created) })
}

// user is what uses a revision of a task definition. During a deployment, a
// service uses several.
type user struct{ service, name, definition string }

// usersOf returns the services of a cluster, also those without tasks, and the
// tasks without a service.
func usersOf(ctx context.Context, client ecsAPI, cluster string) (map[user][]uses.TaskStart, error) {
	known, err := services(ctx, client, cluster)
	if err != nil {
		return nil, err
	}
	users, arns := map[user][]uses.TaskStart{}, map[string]string{}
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
		users[u] = append(users[u], uses.TaskStart{Created: task.Created, Started: task.Started})
	}
	return users, nil
}

type setting struct {
	variable, value string
	atStart         bool
	registry        bool // whether it is the login of a registry
}

// settingsOf returns the settings by revision of a task definition.
func (s *Service) settingsOf(ctx context.Context, client ecsAPI, cluster string, users map[user][]uses.TaskStart, names uses.Names) (map[string][]setting, error) {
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
			results[i], err = s.settingsFrom(ctx, client, cluster, name, names)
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
func (s *Service) settingsFrom(ctx context.Context, client ecsAPI, cluster, name string, names uses.Names) ([]setting, error) {
	key := names.Key + "|" + cluster + "|" + name // the cluster tells the account and the region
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
		found = settingsIn(out.TaskDefinition, names)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.settings) >= maxCached {
		clear(s.settings)
	}
	s.settings[key] = found
	return found, nil
}

func settingsIn(d *types.TaskDefinition, names uses.Names) []setting {
	var found []setting
	for _, c := range d.ContainerDefinitions {
		for _, secret := range c.Secrets {
			found = append(found, setting{variable: aws.ToString(secret.Name), value: aws.ToString(secret.ValueFrom), atStart: true})
		}
		if c.RepositoryCredentials != nil {
			found = append(found, setting{value: aws.ToString(c.RepositoryCredentials.CredentialsParameter), atStart: true, registry: true})
		}
		if c.LogConfiguration != nil {
			for _, secret := range c.LogConfiguration.SecretOptions {
				found = append(found, setting{value: aws.ToString(secret.ValueFrom), atStart: true})
			}
		}
		for _, variable := range c.Environment {
			if value, ok := names.Find(aws.ToString(variable.Value)); ok {
				found = append(found, setting{variable: aws.ToString(variable.Name), value: value})
			}
		}
	}
	for _, v := range d.Volumes {
		if fsx := v.FsxWindowsFileServerVolumeConfiguration; fsx != nil && fsx.AuthorizationConfig != nil {
			found = append(found, setting{value: aws.ToString(fsx.AuthorizationConfig.CredentialsParameter), atStart: true})
		}
	}
	slices.SortFunc(found, func(a, b setting) int {
		return cmp.Or(strings.Compare(a.variable, b.variable), strings.Compare(a.value, b.value))
	})
	return slices.Compact(found) // several containers may have the same
}
