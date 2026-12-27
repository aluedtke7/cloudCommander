package awsclient

import (
	"context"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/elasticloadbalancingv2"
)

// LoadBalancing has what the app uses of Elastic Load Balancing.
type LoadBalancing struct {
	describeTargetHealth call[elasticloadbalancingv2.DescribeTargetHealthInput, elasticloadbalancingv2.DescribeTargetHealthOutput, elasticloadbalancingv2.Options]
}

// NewLoadBalancing returns a client that gets its credentials from config.
func NewLoadBalancing(config aws.Config) LoadBalancing {
	client := elasticloadbalancingv2.NewFromConfig(config)
	return LoadBalancing{
		describeTargetHealth: client.DescribeTargetHealth,
	}
}

func (c LoadBalancing) DescribeTargetHealth(ctx context.Context, in *elasticloadbalancingv2.DescribeTargetHealthInput, options ...func(*elasticloadbalancingv2.Options)) (*elasticloadbalancingv2.DescribeTargetHealthOutput, error) {
	return c.describeTargetHealth(ctx, in, options...)
}
