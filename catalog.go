package main

import (
	"context"
	"slices"
	"strings"

	"github.com/aluedtke7/cloudCommander/internal/apigateway"
	"github.com/aluedtke7/cloudCommander/internal/catalog"
	"github.com/aluedtke7/cloudCommander/internal/dashboards"
	"github.com/aluedtke7/cloudCommander/internal/dynamodb"
	"github.com/aluedtke7/cloudCommander/internal/ec2"
	"github.com/aluedtke7/cloudCommander/internal/ecr"
	"github.com/aluedtke7/cloudCommander/internal/ecs"
	"github.com/aluedtke7/cloudCommander/internal/elasticache"
	"github.com/aluedtke7/cloudCommander/internal/lambda"
	"github.com/aluedtke7/cloudCommander/internal/logs"
	"github.com/aluedtke7/cloudCommander/internal/parameters"
	"github.com/aluedtke7/cloudCommander/internal/rds"
	"github.com/aluedtke7/cloudCommander/internal/secretsmanager"
	"github.com/aluedtke7/cloudCommander/internal/sns"
	"github.com/aluedtke7/cloudCommander/internal/sqs"
	"github.com/aluedtke7/cloudCommander/internal/stepfunctions"
)

// resourceSources lets the catalog list what the AWS services know.
func resourceSources(machines *stepfunctions.Service, containers *ecs.Service, containerLogs *logs.Service, functions *lambda.Service, images *ecr.Service, servers *ec2.Service, queues *sqs.Service, settings *parameters.Service, secrets *secretsmanager.Service, topics *sns.Service, apis *apigateway.Service, tables *dynamodb.Service, databases *rds.Service, caches *elasticache.Service, boards *dashboards.Service) map[catalog.Kind]catalog.Source {
	return map[catalog.Kind]catalog.Source{
		catalog.StateMachine: source(machines.StateMachines, func(m stepfunctions.StateMachine) catalog.Resource {
			return catalog.Resource{Kind: catalog.StateMachine, ID: m.ARN, Name: m.Name}
		}),
		catalog.Cluster: source(containers.Clusters, func(c ecs.ClusterInfo) catalog.Resource {
			return catalog.Resource{Kind: catalog.Cluster, ID: c.ARN, Name: c.Name}
		}),
		catalog.ECSService: source(containers.ServiceNames, func(s ecs.ServiceName) catalog.Resource {
			return catalog.Resource{Kind: catalog.ECSService, ID: s.ARN, Name: s.Name, Parent: s.Cluster}
		}),
		catalog.TaskDefinition: source(containers.Families, func(name string) catalog.Resource {
			return catalog.Resource{Kind: catalog.TaskDefinition, ID: name, Name: name}
		}),
		catalog.LogGroup: source(containerLogs.Groups, func(g logs.Group) catalog.Resource {
			return catalog.Resource{Kind: catalog.LogGroup, ID: g.Name, Name: g.Name}
		}),
		catalog.Function: source(functions.Functions, func(f lambda.Function) catalog.Resource {
			return catalog.Resource{Kind: catalog.Function, ID: f.ARN, Name: f.Name}
		}),
		catalog.Repository: source(images.Repositories, func(r ecr.Repository) catalog.Resource {
			return catalog.Resource{Kind: catalog.Repository, ID: r.ARN, Name: r.Name}
		}),
		catalog.Instance: source(lasting(servers), func(i ec2.Instance) catalog.Resource {
			return catalog.Resource{Kind: catalog.Instance, ID: i.ID, Name: i.Label}
		}),
		catalog.Queue: source(queues.Names, func(q sqs.QueueName) catalog.Resource {
			return catalog.Resource{Kind: catalog.Queue, ID: q.URL, Name: q.Name}
		}),
		catalog.Parameter: source(settings.Names, func(name string) catalog.Resource {
			return catalog.Resource{Kind: catalog.Parameter, ID: name, Name: name}
		}),
		catalog.Secret: source(secrets.Names, func(s secretsmanager.SecretName) catalog.Resource {
			return catalog.Resource{Kind: catalog.Secret, ID: s.ARN, Name: s.Name}
		}),
		catalog.Topic: source(topics.Names, func(t sns.TopicName) catalog.Resource {
			return catalog.Resource{Kind: catalog.Topic, ID: t.ARN, Name: t.Name}
		}),
		catalog.API: source(apis.Names, func(a apigateway.API) catalog.Resource {
			return catalog.Resource{Kind: catalog.API, ID: a.ID, Name: a.Name, Parent: string(a.Kind)}
		}),
		catalog.Table: source(tables.Names, func(name string) catalog.Resource {
			return catalog.Resource{Kind: catalog.Table, ID: name, Name: name}
		}),
		catalog.Cache: source(caches.Names, func(c elasticache.Cache) catalog.Resource {
			return catalog.Resource{Kind: catalog.Cache, ID: c.ARN, Name: c.Name}
		}),
		catalog.Database: source(databases.Names, func(d rds.Database) catalog.Resource {
			resource := catalog.Resource{Kind: catalog.Database, ID: d.ARN, Name: d.Name}
			if d.IsCluster {
				resource.Parent = "cluster" // as an instance of the same name is something else
			}
			return resource
		}),
		catalog.Dashboard: source(boards.List, func(d dashboards.Entry) catalog.Resource {
			return catalog.Resource{Kind: catalog.Dashboard, ID: d.Name, Name: d.Name}
		}),
	}
}

// lasting lists the instances that are not terminated.
func lasting(servers *ec2.Service) func(context.Context, string) ([]ec2.Instance, error) {
	return func(ctx context.Context, stageID string) ([]ec2.Instance, error) {
		list, err := servers.Instances(ctx, stageID)
		return slices.DeleteFunc(list.Instances, ec2.Instance.IsTerminated), err
	}
}

// source turns the list of an AWS service into resources, sorted by name.
func source[T any](list func(context.Context, string) ([]T, error), resource func(T) catalog.Resource) catalog.Source {
	return func(ctx context.Context, stageID string) ([]catalog.Resource, error) {
		items, err := list(ctx, stageID)
		if err != nil {
			return nil, err
		}
		resources := make([]catalog.Resource, 0, len(items))
		for _, item := range items {
			resources = append(resources, resource(item))
		}
		slices.SortStableFunc(resources, func(a, b catalog.Resource) int {
			return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
		})
		return resources, nil
	}
}
