package awsclient

import (
	"context"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatch"
)

// CloudWatch has what the app uses of CloudWatch metrics.
type CloudWatch struct {
	listMetrics   call[cloudwatch.ListMetricsInput, cloudwatch.ListMetricsOutput, cloudwatch.Options]
	getMetricData call[cloudwatch.GetMetricDataInput, cloudwatch.GetMetricDataOutput, cloudwatch.Options]
}

// NewCloudWatch returns a client that gets its credentials from config.
func NewCloudWatch(config aws.Config) CloudWatch {
	client := cloudwatch.NewFromConfig(config)
	return CloudWatch{
		listMetrics:   client.ListMetrics,
		getMetricData: client.GetMetricData,
	}
}

func (c CloudWatch) ListMetrics(ctx context.Context, in *cloudwatch.ListMetricsInput, options ...func(*cloudwatch.Options)) (*cloudwatch.ListMetricsOutput, error) {
	return c.listMetrics(ctx, in, options...)
}

func (c CloudWatch) GetMetricData(ctx context.Context, in *cloudwatch.GetMetricDataInput, options ...func(*cloudwatch.Options)) (*cloudwatch.GetMetricDataOutput, error) {
	return c.getMetricData(ctx, in, options...)
}
