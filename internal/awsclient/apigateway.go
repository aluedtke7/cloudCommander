package awsclient

import (
	"context"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/apigateway"
)

// APIGateway has what the app uses of API Gateway for REST APIs.
type APIGateway struct {
	getRestApis    call[apigateway.GetRestApisInput, apigateway.GetRestApisOutput, apigateway.Options]
	getStages      call[apigateway.GetStagesInput, apigateway.GetStagesOutput, apigateway.Options]
	getResources   call[apigateway.GetResourcesInput, apigateway.GetResourcesOutput, apigateway.Options]
	getAuthorizers call[apigateway.GetAuthorizersInput, apigateway.GetAuthorizersOutput, apigateway.Options]
	getDeployment  call[apigateway.GetDeploymentInput, apigateway.GetDeploymentOutput, apigateway.Options]
	getDeployments call[apigateway.GetDeploymentsInput, apigateway.GetDeploymentsOutput, apigateway.Options]
	updateStage    call[apigateway.UpdateStageInput, apigateway.UpdateStageOutput, apigateway.Options]
}

// NewAPIGateway returns a client that gets its credentials from config.
func NewAPIGateway(config aws.Config) APIGateway {
	client := apigateway.NewFromConfig(config)
	return APIGateway{
		getRestApis:    client.GetRestApis,
		getStages:      client.GetStages,
		getResources:   client.GetResources,
		getAuthorizers: client.GetAuthorizers,
		getDeployment:  client.GetDeployment,
		getDeployments: client.GetDeployments,
		updateStage:    client.UpdateStage,
	}
}

func (c APIGateway) GetRestApis(ctx context.Context, in *apigateway.GetRestApisInput, options ...func(*apigateway.Options)) (*apigateway.GetRestApisOutput, error) {
	return c.getRestApis(ctx, in, options...)
}

func (c APIGateway) GetStages(ctx context.Context, in *apigateway.GetStagesInput, options ...func(*apigateway.Options)) (*apigateway.GetStagesOutput, error) {
	return c.getStages(ctx, in, options...)
}

func (c APIGateway) GetResources(ctx context.Context, in *apigateway.GetResourcesInput, options ...func(*apigateway.Options)) (*apigateway.GetResourcesOutput, error) {
	return c.getResources(ctx, in, options...)
}

func (c APIGateway) GetAuthorizers(ctx context.Context, in *apigateway.GetAuthorizersInput, options ...func(*apigateway.Options)) (*apigateway.GetAuthorizersOutput, error) {
	return c.getAuthorizers(ctx, in, options...)
}

func (c APIGateway) GetDeployment(ctx context.Context, in *apigateway.GetDeploymentInput, options ...func(*apigateway.Options)) (*apigateway.GetDeploymentOutput, error) {
	return c.getDeployment(ctx, in, options...)
}

func (c APIGateway) GetDeployments(ctx context.Context, in *apigateway.GetDeploymentsInput, options ...func(*apigateway.Options)) (*apigateway.GetDeploymentsOutput, error) {
	return c.getDeployments(ctx, in, options...)
}

func (c APIGateway) UpdateStage(ctx context.Context, in *apigateway.UpdateStageInput, options ...func(*apigateway.Options)) (*apigateway.UpdateStageOutput, error) {
	return c.updateStage(ctx, in, options...)
}
