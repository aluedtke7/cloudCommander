package awsclient

import (
	"context"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sns"
)

// SNS has what the app uses of SNS.
type SNS struct {
	listTopics                call[sns.ListTopicsInput, sns.ListTopicsOutput, sns.Options]
	listSubscriptions         call[sns.ListSubscriptionsInput, sns.ListSubscriptionsOutput, sns.Options]
	listSubscriptionsByTopic  call[sns.ListSubscriptionsByTopicInput, sns.ListSubscriptionsByTopicOutput, sns.Options]
	getTopicAttributes        call[sns.GetTopicAttributesInput, sns.GetTopicAttributesOutput, sns.Options]
	getSubscriptionAttributes call[sns.GetSubscriptionAttributesInput, sns.GetSubscriptionAttributesOutput, sns.Options]
	publish                   call[sns.PublishInput, sns.PublishOutput, sns.Options]
}

// NewSNS returns a client that gets its credentials from config.
func NewSNS(config aws.Config) SNS {
	client := sns.NewFromConfig(config)
	return SNS{
		listTopics:                client.ListTopics,
		listSubscriptions:         client.ListSubscriptions,
		listSubscriptionsByTopic:  client.ListSubscriptionsByTopic,
		getTopicAttributes:        client.GetTopicAttributes,
		getSubscriptionAttributes: client.GetSubscriptionAttributes,
		publish:                   client.Publish,
	}
}

func (c SNS) ListTopics(ctx context.Context, in *sns.ListTopicsInput, options ...func(*sns.Options)) (*sns.ListTopicsOutput, error) {
	return c.listTopics(ctx, in, options...)
}

func (c SNS) ListSubscriptions(ctx context.Context, in *sns.ListSubscriptionsInput, options ...func(*sns.Options)) (*sns.ListSubscriptionsOutput, error) {
	return c.listSubscriptions(ctx, in, options...)
}

func (c SNS) ListSubscriptionsByTopic(ctx context.Context, in *sns.ListSubscriptionsByTopicInput, options ...func(*sns.Options)) (*sns.ListSubscriptionsByTopicOutput, error) {
	return c.listSubscriptionsByTopic(ctx, in, options...)
}

func (c SNS) GetTopicAttributes(ctx context.Context, in *sns.GetTopicAttributesInput, options ...func(*sns.Options)) (*sns.GetTopicAttributesOutput, error) {
	return c.getTopicAttributes(ctx, in, options...)
}

func (c SNS) GetSubscriptionAttributes(ctx context.Context, in *sns.GetSubscriptionAttributesInput, options ...func(*sns.Options)) (*sns.GetSubscriptionAttributesOutput, error) {
	return c.getSubscriptionAttributes(ctx, in, options...)
}

func (c SNS) Publish(ctx context.Context, in *sns.PublishInput, options ...func(*sns.Options)) (*sns.PublishOutput, error) {
	return c.publish(ctx, in, options...)
}
