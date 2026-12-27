package awsclient

import (
	"context"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/lambda"
)

// Lambda has what the app uses of Lambda.
type Lambda struct {
	invoke                   call[lambda.InvokeInput, lambda.InvokeOutput, lambda.Options]
	listFunctions            call[lambda.ListFunctionsInput, lambda.ListFunctionsOutput, lambda.Options]
	getFunctionConfiguration call[lambda.GetFunctionConfigurationInput, lambda.GetFunctionConfigurationOutput, lambda.Options]
	getFunction              call[lambda.GetFunctionInput, lambda.GetFunctionOutput, lambda.Options]
	listAliases              call[lambda.ListAliasesInput, lambda.ListAliasesOutput, lambda.Options]
	listEventSourceMappings  call[lambda.ListEventSourceMappingsInput, lambda.ListEventSourceMappingsOutput, lambda.Options]
	getPolicy                call[lambda.GetPolicyInput, lambda.GetPolicyOutput, lambda.Options]
}

// NewLambda returns a client that gets its credentials from config.
func NewLambda(config aws.Config) Lambda {
	client := lambda.NewFromConfig(config)
	return Lambda{
		invoke:                   client.Invoke,
		listFunctions:            client.ListFunctions,
		getFunctionConfiguration: client.GetFunctionConfiguration,
		getFunction:              client.GetFunction,
		listAliases:              client.ListAliases,
		listEventSourceMappings:  client.ListEventSourceMappings,
		getPolicy:                client.GetPolicy,
	}
}

func (c Lambda) Invoke(ctx context.Context, in *lambda.InvokeInput, options ...func(*lambda.Options)) (*lambda.InvokeOutput, error) {
	return c.invoke(ctx, in, options...)
}

func (c Lambda) ListFunctions(ctx context.Context, in *lambda.ListFunctionsInput, options ...func(*lambda.Options)) (*lambda.ListFunctionsOutput, error) {
	return c.listFunctions(ctx, in, options...)
}

func (c Lambda) GetFunctionConfiguration(ctx context.Context, in *lambda.GetFunctionConfigurationInput, options ...func(*lambda.Options)) (*lambda.GetFunctionConfigurationOutput, error) {
	return c.getFunctionConfiguration(ctx, in, options...)
}

func (c Lambda) GetFunction(ctx context.Context, in *lambda.GetFunctionInput, options ...func(*lambda.Options)) (*lambda.GetFunctionOutput, error) {
	return c.getFunction(ctx, in, options...)
}

func (c Lambda) ListAliases(ctx context.Context, in *lambda.ListAliasesInput, options ...func(*lambda.Options)) (*lambda.ListAliasesOutput, error) {
	return c.listAliases(ctx, in, options...)
}

func (c Lambda) ListEventSourceMappings(ctx context.Context, in *lambda.ListEventSourceMappingsInput, options ...func(*lambda.Options)) (*lambda.ListEventSourceMappingsOutput, error) {
	return c.listEventSourceMappings(ctx, in, options...)
}

func (c Lambda) GetPolicy(ctx context.Context, in *lambda.GetPolicyInput, options ...func(*lambda.Options)) (*lambda.GetPolicyOutput, error) {
	return c.getPolicy(ctx, in, options...)
}
