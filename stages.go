package main

import (
	"path/filepath"
	"slices"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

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
	"github.com/aluedtke7/cloudCommander/internal/secret"
	"github.com/aluedtke7/cloudCommander/internal/secretsmanager"
	"github.com/aluedtke7/cloudCommander/internal/signin"
	"github.com/aluedtke7/cloudCommander/internal/sns"
	"github.com/aluedtke7/cloudCommander/internal/sqs"
	"github.com/aluedtke7/cloudCommander/internal/stage"
	"github.com/aluedtke7/cloudCommander/internal/stepfunctions"
	"github.com/aluedtke7/cloudCommander/internal/uses"
)

// stagesChangedEvent tells every window about new stages and sign-in states.
const stagesChangedEvent = "stages:changed"

// keychainEntry names the app's entry in the keychain. A variable, so that a
// test build does not touch the real one.
var keychainEntry = "cloudCommander"

// logSavingEvent tells how many lines of a log are saved already.
const logSavingEvent = "logs:saving"

// favouritesChangedEvent tells every window about new favourites.
const favouritesChangedEvent = "favourites:changed"

// dashboardsChangedEvent tells every window about new dashboards of the user.
const dashboardsChangedEvent = "dashboards:changed"

func init() {
	application.RegisterEvent[[]dashboards.Own](dashboardsChangedEvent)
	application.RegisterEvent[[]catalog.Favourite](favouritesChangedEvent)
	application.RegisterEvent[int](logSavingEvent)
	application.RegisterEvent[[]signin.View](stagesChangedEvent)
}

// addStages registers the stages, their sign-ins and the AWS services with app. The first check
// follows once the app has started.
func addStages(app *application.App, windows *Windows, configDir string) {
	stages, err := stage.Open(filepath.Join(configDir, "stages.json"))
	if err != nil {
		app.Logger.Error("start without stages", "error", err)
	}
	var names *catalog.Service
	var images *ecr.Service
	var parameterStore *parameters.Service
	var secrets *secretsmanager.Service
	var containers *ecs.Service
	var apis *apigateway.Service
	var tables *dynamodb.Service
	var databases *rds.Service
	var caches *elasticache.Service
	service := signin.New(signin.Options{
		Stages:      stages,
		Secrets:     secret.NewVault(secret.Keychain{Service: keychainEntry}),
		OpenBrowser: app.Browser.OpenURL,
		Page: func(success bool) (title, text string) {
			messages := windows.text()
			if success {
				return messages["signin.page.done"], messages["signin.page.close"]
			}
			return messages["signin.page.failed"], messages["signin.page.retry"]
		},
		Changed: func(views []signin.View) {
			if names != nil {
				names.Forget()
				images.Forget()
				parameterStore.Forget()
				secrets.Forget()
				containers.Forget()
				apis.Forget()
				tables.Forget()
				databases.Forget()
				caches.Forget()
			}
			app.Event.Emit(stagesChangedEvent, views)
		},
		Log: app.Logger,
	})
	stepFunctions, err := stepfunctions.New(service.Config, service.Allow, filepath.Join(configDir, "filters.json"))
	if err != nil {
		app.Logger.Error("start without filters", "error", err)
	}
	containers, err = ecs.New(service.Config, service.Allow, filepath.Join(configDir, "ecs-filters.json"))
	if err != nil {
		app.Logger.Error("start without ECS filters", "error", err)
	}
	containerLogs, err := logs.New(service.Config, filepath.Join(configDir, "log-containers.json"),
		func(lines int) { app.Event.Emit(logSavingEvent, lines) })
	if err != nil {
		app.Logger.Error("start without chosen containers", "error", err)
	}
	functions, err := lambda.New(service.Config, service.Allow, filepath.Join(configDir, "lambda-filters.json"))
	if err != nil {
		app.Logger.Error("start without Lambda filters", "error", err)
	}
	images, err = ecr.New(ecr.Options{
		Config: service.Config, Allow: service.Allow, SignedIn: service.SignedIn, Sources: imageUses(containers, functions),
	}, filepath.Join(configDir, "ecr-filters.json"))
	if err != nil {
		app.Logger.Error("start without ECR filters", "error", err)
	}
	servers, err := ec2.New(service.Config, service.Allow, filepath.Join(configDir, "ec2-filters.json"))
	if err != nil {
		app.Logger.Error("start without EC2 filters", "error", err)
	}
	queues, err := sqs.New(service.Config, service.Allow, filepath.Join(configDir, "sqs-filters.json"))
	if err != nil {
		app.Logger.Error("start without SQS filters", "error", err)
	}
	topics, err := sns.New(service.Config, service.Allow, filepath.Join(configDir, "sns-filters.json"))
	if err != nil {
		app.Logger.Error("start without SNS filters", "error", err)
	}
	apis, err = apigateway.New(service.Config, service.Allow, filepath.Join(configDir, "api-filters.json"))
	if err != nil {
		app.Logger.Error("start without API Gateway filters", "error", err)
	}
	// What uses parameters, secrets, tables, databases and caches.
	settingUses := []uses.Source{containers.References, functions.References}
	databases, err = rds.New(service.Config, service.Allow, settingUses, filepath.Join(configDir, "database-filters.json"))
	if err != nil {
		app.Logger.Error("start without RDS filters", "error", err)
	}
	caches, err = elasticache.New(service.Config, service.Allow, settingUses, filepath.Join(configDir, "cache-filters.json"))
	if err != nil {
		app.Logger.Error("start without ElastiCache filters", "error", err)
	}
	tables, err = dynamodb.New(service.Config, service.Allow, append(slices.Clone(settingUses), stepFunctions.TableReferences), dynamodb.Paths{
		Filters: filepath.Join(configDir, "table-filters.json"), Queries: filepath.Join(configDir, "table-queries.json"),
	})
	if err != nil {
		app.Logger.Error("start without what was remembered for DynamoDB", "error", err)
	}
	parameterStore, err = parameters.New(service.Config, service.Allow, settingUses, filepath.Join(configDir, "parameter-filters.json"))
	if err != nil {
		app.Logger.Error("start without filters of the Parameter Store", "error", err)
	}
	secrets, err = secretsmanager.New(service.Config, service.Allow, settingUses, filepath.Join(configDir, "secret-filters.json"))
	if err != nil {
		app.Logger.Error("start without filters of the Secrets Manager", "error", err)
	}
	boards, err := dashboards.New(service.Config, dashboards.Paths{
		Ranges: filepath.Join(configDir, "dashboard-ranges.json"), Own: filepath.Join(configDir, "dashboards.json"),
	}, func(all []dashboards.Own) { app.Event.Emit(dashboardsChangedEvent, all) })
	if err != nil {
		app.Logger.Error("start without dashboards", "error", err)
	}
	names, err = catalog.New(resourceSources(stepFunctions, containers, containerLogs, functions, images, servers, queues, parameterStore, secrets, topics, apis, tables, databases, caches, boards), filepath.Join(configDir, "favourites.json"),
		func(all []catalog.Favourite) { app.Event.Emit(favouritesChangedEvent, all) })
	if err != nil {
		app.Logger.Error("start without favourites", "error", err)
	}
	app.RegisterService(application.NewService(service))
	app.RegisterService(application.NewService(names))
	app.RegisterService(application.NewService(stepFunctions))
	app.RegisterService(application.NewService(containers))
	app.RegisterService(application.NewService(containerLogs))
	app.RegisterService(application.NewService(functions))
	app.RegisterService(application.NewService(images))
	app.RegisterService(application.NewService(servers))
	app.RegisterService(application.NewService(queues))
	app.RegisterService(application.NewService(parameterStore))
	app.RegisterService(application.NewService(secrets))
	app.RegisterService(application.NewService(topics))
	app.RegisterService(application.NewService(apis))
	app.RegisterService(application.NewService(tables))
	app.RegisterService(application.NewService(databases))
	app.RegisterService(application.NewService(caches))
	app.RegisterService(application.NewService(boards))
	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		go service.Run(app.Context(), windows.settings.Get().Settings.RenewSignIns)
	})
}
