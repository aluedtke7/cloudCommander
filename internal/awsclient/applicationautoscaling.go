package awsclient

import (
	"context"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/applicationautoscaling"
)

// AutoScaling has what the app uses of Application Auto Scaling.
type AutoScaling struct {
	describeScalableTargets call[applicationautoscaling.DescribeScalableTargetsInput, applicationautoscaling.DescribeScalableTargetsOutput, applicationautoscaling.Options]
}

// NewAutoScaling returns a client that gets its credentials from config.
func NewAutoScaling(config aws.Config) AutoScaling {
	client := applicationautoscaling.NewFromConfig(config)
	return AutoScaling{
		describeScalableTargets: client.DescribeScalableTargets,
	}
}

func (c AutoScaling) DescribeScalableTargets(ctx context.Context, in *applicationautoscaling.DescribeScalableTargetsInput, options ...func(*applicationautoscaling.Options)) (*applicationautoscaling.DescribeScalableTargetsOutput, error) {
	return c.describeScalableTargets(ctx, in, options...)
}
