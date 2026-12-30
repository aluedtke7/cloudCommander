package awsclient

import (
	"context"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
)

// SQS has what the app uses of SQS.
type SQS struct {
	listQueues                   call[sqs.ListQueuesInput, sqs.ListQueuesOutput, sqs.Options]
	getQueueUrl                  call[sqs.GetQueueUrlInput, sqs.GetQueueUrlOutput, sqs.Options]
	getQueueAttributes           call[sqs.GetQueueAttributesInput, sqs.GetQueueAttributesOutput, sqs.Options]
	listDeadLetterSourceQueues   call[sqs.ListDeadLetterSourceQueuesInput, sqs.ListDeadLetterSourceQueuesOutput, sqs.Options]
	receiveMessage               call[sqs.ReceiveMessageInput, sqs.ReceiveMessageOutput, sqs.Options]
	changeMessageVisibilityBatch call[sqs.ChangeMessageVisibilityBatchInput, sqs.ChangeMessageVisibilityBatchOutput, sqs.Options]
	deleteMessageBatch           call[sqs.DeleteMessageBatchInput, sqs.DeleteMessageBatchOutput, sqs.Options]
	sendMessage                  call[sqs.SendMessageInput, sqs.SendMessageOutput, sqs.Options]
	purgeQueue                   call[sqs.PurgeQueueInput, sqs.PurgeQueueOutput, sqs.Options]
	startMessageMoveTask         call[sqs.StartMessageMoveTaskInput, sqs.StartMessageMoveTaskOutput, sqs.Options]
	listMessageMoveTasks         call[sqs.ListMessageMoveTasksInput, sqs.ListMessageMoveTasksOutput, sqs.Options]
	cancelMessageMoveTask        call[sqs.CancelMessageMoveTaskInput, sqs.CancelMessageMoveTaskOutput, sqs.Options]
}

// NewSQS returns a client that gets its credentials from config.
func NewSQS(config aws.Config) SQS {
	client := sqs.NewFromConfig(config)
	return SQS{
		listQueues:                   client.ListQueues,
		getQueueUrl:                  client.GetQueueUrl,
		getQueueAttributes:           client.GetQueueAttributes,
		listDeadLetterSourceQueues:   client.ListDeadLetterSourceQueues,
		receiveMessage:               client.ReceiveMessage,
		changeMessageVisibilityBatch: client.ChangeMessageVisibilityBatch,
		deleteMessageBatch:           client.DeleteMessageBatch,
		sendMessage:                  client.SendMessage,
		purgeQueue:                   client.PurgeQueue,
		startMessageMoveTask:         client.StartMessageMoveTask,
		listMessageMoveTasks:         client.ListMessageMoveTasks,
		cancelMessageMoveTask:        client.CancelMessageMoveTask,
	}
}

func (c SQS) ListQueues(ctx context.Context, in *sqs.ListQueuesInput, options ...func(*sqs.Options)) (*sqs.ListQueuesOutput, error) {
	return c.listQueues(ctx, in, options...)
}

func (c SQS) GetQueueUrl(ctx context.Context, in *sqs.GetQueueUrlInput, options ...func(*sqs.Options)) (*sqs.GetQueueUrlOutput, error) {
	return c.getQueueUrl(ctx, in, options...)
}

func (c SQS) GetQueueAttributes(ctx context.Context, in *sqs.GetQueueAttributesInput, options ...func(*sqs.Options)) (*sqs.GetQueueAttributesOutput, error) {
	return c.getQueueAttributes(ctx, in, options...)
}

func (c SQS) ListDeadLetterSourceQueues(ctx context.Context, in *sqs.ListDeadLetterSourceQueuesInput, options ...func(*sqs.Options)) (*sqs.ListDeadLetterSourceQueuesOutput, error) {
	return c.listDeadLetterSourceQueues(ctx, in, options...)
}

func (c SQS) ReceiveMessage(ctx context.Context, in *sqs.ReceiveMessageInput, options ...func(*sqs.Options)) (*sqs.ReceiveMessageOutput, error) {
	return c.receiveMessage(ctx, in, options...)
}

func (c SQS) ChangeMessageVisibilityBatch(ctx context.Context, in *sqs.ChangeMessageVisibilityBatchInput, options ...func(*sqs.Options)) (*sqs.ChangeMessageVisibilityBatchOutput, error) {
	return c.changeMessageVisibilityBatch(ctx, in, options...)
}

func (c SQS) DeleteMessageBatch(ctx context.Context, in *sqs.DeleteMessageBatchInput, options ...func(*sqs.Options)) (*sqs.DeleteMessageBatchOutput, error) {
	return c.deleteMessageBatch(ctx, in, options...)
}

func (c SQS) SendMessage(ctx context.Context, in *sqs.SendMessageInput, options ...func(*sqs.Options)) (*sqs.SendMessageOutput, error) {
	return c.sendMessage(ctx, in, options...)
}

func (c SQS) PurgeQueue(ctx context.Context, in *sqs.PurgeQueueInput, options ...func(*sqs.Options)) (*sqs.PurgeQueueOutput, error) {
	return c.purgeQueue(ctx, in, options...)
}

func (c SQS) StartMessageMoveTask(ctx context.Context, in *sqs.StartMessageMoveTaskInput, options ...func(*sqs.Options)) (*sqs.StartMessageMoveTaskOutput, error) {
	return c.startMessageMoveTask(ctx, in, options...)
}

func (c SQS) ListMessageMoveTasks(ctx context.Context, in *sqs.ListMessageMoveTasksInput, options ...func(*sqs.Options)) (*sqs.ListMessageMoveTasksOutput, error) {
	return c.listMessageMoveTasks(ctx, in, options...)
}

func (c SQS) CancelMessageMoveTask(ctx context.Context, in *sqs.CancelMessageMoveTaskInput, options ...func(*sqs.Options)) (*sqs.CancelMessageMoveTaskOutput, error) {
	return c.cancelMessageMoveTask(ctx, in, options...)
}
