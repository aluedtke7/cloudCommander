package awsclient

import (
	"context"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/apigatewayv2"
)

// APIGatewayV2 has what the app uses of API Gateway for HTTP and WebSocket APIs, and for the
// domains of all APIs.
type APIGatewayV2 struct {
	getApis         call[apigatewayv2.GetApisInput, apigatewayv2.GetApisOutput, apigatewayv2.Options]
	getApi          call[apigatewayv2.GetApiInput, apigatewayv2.GetApiOutput, apigatewayv2.Options]
	getStages       call[apigatewayv2.GetStagesInput, apigatewayv2.GetStagesOutput, apigatewayv2.Options]
	getRoutes       call[apigatewayv2.GetRoutesInput, apigatewayv2.GetRoutesOutput, apigatewayv2.Options]
	getIntegrations call[apigatewayv2.GetIntegrationsInput, apigatewayv2.GetIntegrationsOutput, apigatewayv2.Options]
	getAuthorizers  call[apigatewayv2.GetAuthorizersInput, apigatewayv2.GetAuthorizersOutput, apigatewayv2.Options]
	getDeployment   call[apigatewayv2.GetDeploymentInput, apigatewayv2.GetDeploymentOutput, apigatewayv2.Options]
	getDomainNames  call[apigatewayv2.GetDomainNamesInput, apigatewayv2.GetDomainNamesOutput, apigatewayv2.Options]
	getApiMappings  call[apigatewayv2.GetApiMappingsInput, apigatewayv2.GetApiMappingsOutput, apigatewayv2.Options]
	getDeployments  call[apigatewayv2.GetDeploymentsInput, apigatewayv2.GetDeploymentsOutput, apigatewayv2.Options]
	updateStage     call[apigatewayv2.UpdateStageInput, apigatewayv2.UpdateStageOutput, apigatewayv2.Options]
}

// NewAPIGatewayV2 returns a client that gets its credentials from config.
func NewAPIGatewayV2(config aws.Config) APIGatewayV2 {
	client := apigatewayv2.NewFromConfig(config)
	return APIGatewayV2{
		getApis:         client.GetApis,
		getApi:          client.GetApi,
		getStages:       client.GetStages,
		getRoutes:       client.GetRoutes,
		getIntegrations: client.GetIntegrations,
		getAuthorizers:  client.GetAuthorizers,
		getDeployment:   client.GetDeployment,
		getDomainNames:  client.GetDomainNames,
		getApiMappings:  client.GetApiMappings,
		getDeployments:  client.GetDeployments,
		updateStage:     client.UpdateStage,
	}
}

func (c APIGatewayV2) GetApis(ctx context.Context, in *apigatewayv2.GetApisInput, options ...func(*apigatewayv2.Options)) (*apigatewayv2.GetApisOutput, error) {
	return c.getApis(ctx, in, options...)
}

func (c APIGatewayV2) GetApi(ctx context.Context, in *apigatewayv2.GetApiInput, options ...func(*apigatewayv2.Options)) (*apigatewayv2.GetApiOutput, error) {
	return c.getApi(ctx, in, options...)
}

func (c APIGatewayV2) GetStages(ctx context.Context, in *apigatewayv2.GetStagesInput, options ...func(*apigatewayv2.Options)) (*apigatewayv2.GetStagesOutput, error) {
	return c.getStages(ctx, in, options...)
}

func (c APIGatewayV2) GetRoutes(ctx context.Context, in *apigatewayv2.GetRoutesInput, options ...func(*apigatewayv2.Options)) (*apigatewayv2.GetRoutesOutput, error) {
	return c.getRoutes(ctx, in, options...)
}

func (c APIGatewayV2) GetIntegrations(ctx context.Context, in *apigatewayv2.GetIntegrationsInput, options ...func(*apigatewayv2.Options)) (*apigatewayv2.GetIntegrationsOutput, error) {
	return c.getIntegrations(ctx, in, options...)
}

func (c APIGatewayV2) GetAuthorizers(ctx context.Context, in *apigatewayv2.GetAuthorizersInput, options ...func(*apigatewayv2.Options)) (*apigatewayv2.GetAuthorizersOutput, error) {
	return c.getAuthorizers(ctx, in, options...)
}

func (c APIGatewayV2) GetDeployment(ctx context.Context, in *apigatewayv2.GetDeploymentInput, options ...func(*apigatewayv2.Options)) (*apigatewayv2.GetDeploymentOutput, error) {
	return c.getDeployment(ctx, in, options...)
}

func (c APIGatewayV2) GetDomainNames(ctx context.Context, in *apigatewayv2.GetDomainNamesInput, options ...func(*apigatewayv2.Options)) (*apigatewayv2.GetDomainNamesOutput, error) {
	return c.getDomainNames(ctx, in, options...)
}

func (c APIGatewayV2) GetApiMappings(ctx context.Context, in *apigatewayv2.GetApiMappingsInput, options ...func(*apigatewayv2.Options)) (*apigatewayv2.GetApiMappingsOutput, error) {
	return c.getApiMappings(ctx, in, options...)
}

func (c APIGatewayV2) GetDeployments(ctx context.Context, in *apigatewayv2.GetDeploymentsInput, options ...func(*apigatewayv2.Options)) (*apigatewayv2.GetDeploymentsOutput, error) {
	return c.getDeployments(ctx, in, options...)
}

func (c APIGatewayV2) UpdateStage(ctx context.Context, in *apigatewayv2.UpdateStageInput, options ...func(*apigatewayv2.Options)) (*apigatewayv2.UpdateStageOutput, error) {
	return c.updateStage(ctx, in, options...)
}
