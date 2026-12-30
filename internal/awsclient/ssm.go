package awsclient

import (
	"context"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
)

// SSM has what the app uses of the Systems Manager, which the Parameter Store
// belongs to.
type SSM struct {
	describeParameters  call[ssm.DescribeParametersInput, ssm.DescribeParametersOutput, ssm.Options]
	getParameter        call[ssm.GetParameterInput, ssm.GetParameterOutput, ssm.Options]
	getParameters       call[ssm.GetParametersInput, ssm.GetParametersOutput, ssm.Options]
	getParameterHistory call[ssm.GetParameterHistoryInput, ssm.GetParameterHistoryOutput, ssm.Options]
	listTagsForResource call[ssm.ListTagsForResourceInput, ssm.ListTagsForResourceOutput, ssm.Options]
	putParameter        call[ssm.PutParameterInput, ssm.PutParameterOutput, ssm.Options]
	deleteParameter     call[ssm.DeleteParameterInput, ssm.DeleteParameterOutput, ssm.Options]
}

// NewSSM returns a client that gets its credentials from config.
func NewSSM(config aws.Config) SSM {
	client := ssm.NewFromConfig(config)
	return SSM{
		describeParameters:  client.DescribeParameters,
		getParameter:        client.GetParameter,
		getParameters:       client.GetParameters,
		getParameterHistory: client.GetParameterHistory,
		listTagsForResource: client.ListTagsForResource,
		putParameter:        client.PutParameter,
		deleteParameter:     client.DeleteParameter,
	}
}

func (c SSM) DescribeParameters(ctx context.Context, in *ssm.DescribeParametersInput, options ...func(*ssm.Options)) (*ssm.DescribeParametersOutput, error) {
	return c.describeParameters(ctx, in, options...)
}

func (c SSM) GetParameter(ctx context.Context, in *ssm.GetParameterInput, options ...func(*ssm.Options)) (*ssm.GetParameterOutput, error) {
	return c.getParameter(ctx, in, options...)
}

func (c SSM) GetParameters(ctx context.Context, in *ssm.GetParametersInput, options ...func(*ssm.Options)) (*ssm.GetParametersOutput, error) {
	return c.getParameters(ctx, in, options...)
}

func (c SSM) GetParameterHistory(ctx context.Context, in *ssm.GetParameterHistoryInput, options ...func(*ssm.Options)) (*ssm.GetParameterHistoryOutput, error) {
	return c.getParameterHistory(ctx, in, options...)
}

func (c SSM) ListTagsForResource(ctx context.Context, in *ssm.ListTagsForResourceInput, options ...func(*ssm.Options)) (*ssm.ListTagsForResourceOutput, error) {
	return c.listTagsForResource(ctx, in, options...)
}

func (c SSM) PutParameter(ctx context.Context, in *ssm.PutParameterInput, options ...func(*ssm.Options)) (*ssm.PutParameterOutput, error) {
	return c.putParameter(ctx, in, options...)
}

func (c SSM) DeleteParameter(ctx context.Context, in *ssm.DeleteParameterInput, options ...func(*ssm.Options)) (*ssm.DeleteParameterOutput, error) {
	return c.deleteParameter(ctx, in, options...)
}
