package sns

import (
	"context"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sns"
	"github.com/aws/aws-sdk-go-v2/service/sns/types"
)

// Draft is a message to send.
type Draft struct {
	Body string `json:"body"`
	// Group and Deduplication are only for a FIFO topic. The latter may be empty if
	// the topic takes it from the content.
	Group         string      `json:"group"`
	Deduplication string      `json:"deduplication"`
	Attributes    []Attribute `json:"attributes"`
}

// AttributeType says how filters compare an attribute.
type AttributeType string

const (
	TypeString AttributeType = "String"
	TypeNumber AttributeType = "Number"
	// TypeArray is a JSON array of strings, numbers, true, false and null.
	TypeArray AttributeType = "String.Array"
)

// Attribute is sent along with a message.
type Attribute struct {
	Name  string        `json:"name"`
	Type  AttributeType `json:"type"`
	Value string        `json:"value"`
}

// Send sends a message to a topic and returns its ID. As with all changes, typed
// is what the user has typed to confirm it: the name of the topic.
func (s *Service) Send(ctx context.Context, stageID, topic, typed string, draft Draft) (string, error) {
	c, err := s.client(stageID)
	if err != nil {
		return "", err
	}
	if err := s.allow(stageID, newTopicName(topic).Name, typed); err != nil {
		return "", err
	}
	in := &sns.PublishInput{TopicArn: &topic, Message: &draft.Body}
	if draft.Group != "" {
		in.MessageGroupId = &draft.Group
	}
	if draft.Deduplication != "" {
		in.MessageDeduplicationId = &draft.Deduplication
	}
	if len(draft.Attributes) > 0 {
		in.MessageAttributes = map[string]types.MessageAttributeValue{}
	}
	for _, a := range draft.Attributes {
		in.MessageAttributes[a.Name] = types.MessageAttributeValue{DataType: aws.String(string(a.Type)), StringValue: &a.Value}
	}
	out, err := c.sns.Publish(ctx, in, once)
	if err != nil {
		return "", err
	}
	return aws.ToString(out.MessageId), nil
}

// once stops the SDK from repeating a request whose answer got lost. It would
// send the message twice.
func once(o *sns.Options) { o.Retryer = aws.NopRetryer{} }
