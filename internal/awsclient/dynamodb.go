package awsclient

import (
	"context"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
)

// DynamoDB has what the app uses of DynamoDB.
type DynamoDB struct {
	listTables                call[dynamodb.ListTablesInput, dynamodb.ListTablesOutput, dynamodb.Options]
	describeTable             call[dynamodb.DescribeTableInput, dynamodb.DescribeTableOutput, dynamodb.Options]
	describeTimeToLive        call[dynamodb.DescribeTimeToLiveInput, dynamodb.DescribeTimeToLiveOutput, dynamodb.Options]
	describeContinuousBackups call[dynamodb.DescribeContinuousBackupsInput, dynamodb.DescribeContinuousBackupsOutput, dynamodb.Options]
	query                     call[dynamodb.QueryInput, dynamodb.QueryOutput, dynamodb.Options]
	scan                      call[dynamodb.ScanInput, dynamodb.ScanOutput, dynamodb.Options]
	getItem                   call[dynamodb.GetItemInput, dynamodb.GetItemOutput, dynamodb.Options]
	putItem                   call[dynamodb.PutItemInput, dynamodb.PutItemOutput, dynamodb.Options]
	updateItem                call[dynamodb.UpdateItemInput, dynamodb.UpdateItemOutput, dynamodb.Options]
	deleteItem                call[dynamodb.DeleteItemInput, dynamodb.DeleteItemOutput, dynamodb.Options]
}

// NewDynamoDB returns a client that gets its credentials from config.
func NewDynamoDB(config aws.Config) DynamoDB {
	client := dynamodb.NewFromConfig(config)
	return DynamoDB{
		listTables:                client.ListTables,
		describeTable:             client.DescribeTable,
		describeTimeToLive:        client.DescribeTimeToLive,
		describeContinuousBackups: client.DescribeContinuousBackups,
		query:                     client.Query,
		scan:                      client.Scan,
		getItem:                   client.GetItem,
		putItem:                   client.PutItem,
		updateItem:                client.UpdateItem,
		deleteItem:                client.DeleteItem,
	}
}

func (c DynamoDB) ListTables(ctx context.Context, in *dynamodb.ListTablesInput, options ...func(*dynamodb.Options)) (*dynamodb.ListTablesOutput, error) {
	return c.listTables(ctx, in, options...)
}

func (c DynamoDB) DescribeTable(ctx context.Context, in *dynamodb.DescribeTableInput, options ...func(*dynamodb.Options)) (*dynamodb.DescribeTableOutput, error) {
	return c.describeTable(ctx, in, options...)
}

func (c DynamoDB) DescribeTimeToLive(ctx context.Context, in *dynamodb.DescribeTimeToLiveInput, options ...func(*dynamodb.Options)) (*dynamodb.DescribeTimeToLiveOutput, error) {
	return c.describeTimeToLive(ctx, in, options...)
}

func (c DynamoDB) DescribeContinuousBackups(ctx context.Context, in *dynamodb.DescribeContinuousBackupsInput, options ...func(*dynamodb.Options)) (*dynamodb.DescribeContinuousBackupsOutput, error) {
	return c.describeContinuousBackups(ctx, in, options...)
}

func (c DynamoDB) Query(ctx context.Context, in *dynamodb.QueryInput, options ...func(*dynamodb.Options)) (*dynamodb.QueryOutput, error) {
	return c.query(ctx, in, options...)
}

func (c DynamoDB) Scan(ctx context.Context, in *dynamodb.ScanInput, options ...func(*dynamodb.Options)) (*dynamodb.ScanOutput, error) {
	return c.scan(ctx, in, options...)
}

func (c DynamoDB) GetItem(ctx context.Context, in *dynamodb.GetItemInput, options ...func(*dynamodb.Options)) (*dynamodb.GetItemOutput, error) {
	return c.getItem(ctx, in, options...)
}

func (c DynamoDB) PutItem(ctx context.Context, in *dynamodb.PutItemInput, options ...func(*dynamodb.Options)) (*dynamodb.PutItemOutput, error) {
	return c.putItem(ctx, in, options...)
}

func (c DynamoDB) UpdateItem(ctx context.Context, in *dynamodb.UpdateItemInput, options ...func(*dynamodb.Options)) (*dynamodb.UpdateItemOutput, error) {
	return c.updateItem(ctx, in, options...)
}

func (c DynamoDB) DeleteItem(ctx context.Context, in *dynamodb.DeleteItemInput, options ...func(*dynamodb.Options)) (*dynamodb.DeleteItemOutput, error) {
	return c.deleteItem(ctx, in, options...)
}
