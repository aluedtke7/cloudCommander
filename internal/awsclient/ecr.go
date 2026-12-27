package awsclient

import (
	"context"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ecr"
)

// ECR has what the app uses of the container registry.
type ECR struct {
	batchDeleteImage          call[ecr.BatchDeleteImageInput, ecr.BatchDeleteImageOutput, ecr.Options]
	describeRepositories      call[ecr.DescribeRepositoriesInput, ecr.DescribeRepositoriesOutput, ecr.Options]
	describeImages            call[ecr.DescribeImagesInput, ecr.DescribeImagesOutput, ecr.Options]
	describeImageScanFindings call[ecr.DescribeImageScanFindingsInput, ecr.DescribeImageScanFindingsOutput, ecr.Options]
}

// NewECR returns a client that gets its credentials from config.
func NewECR(config aws.Config) ECR {
	client := ecr.NewFromConfig(config)
	return ECR{
		batchDeleteImage:          client.BatchDeleteImage,
		describeRepositories:      client.DescribeRepositories,
		describeImages:            client.DescribeImages,
		describeImageScanFindings: client.DescribeImageScanFindings,
	}
}

func (c ECR) BatchDeleteImage(ctx context.Context, in *ecr.BatchDeleteImageInput, options ...func(*ecr.Options)) (*ecr.BatchDeleteImageOutput, error) {
	return c.batchDeleteImage(ctx, in, options...)
}

func (c ECR) DescribeRepositories(ctx context.Context, in *ecr.DescribeRepositoriesInput, options ...func(*ecr.Options)) (*ecr.DescribeRepositoriesOutput, error) {
	return c.describeRepositories(ctx, in, options...)
}

func (c ECR) DescribeImages(ctx context.Context, in *ecr.DescribeImagesInput, options ...func(*ecr.Options)) (*ecr.DescribeImagesOutput, error) {
	return c.describeImages(ctx, in, options...)
}

func (c ECR) DescribeImageScanFindings(ctx context.Context, in *ecr.DescribeImageScanFindingsInput, options ...func(*ecr.Options)) (*ecr.DescribeImageScanFindingsOutput, error) {
	return c.describeImageScanFindings(ctx, in, options...)
}
