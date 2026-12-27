package ec2

import (
	"context"
	"encoding/base64"
	"errors"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ec2"
	"github.com/aws/smithy-go"
)

// Console is what an instance has written to its console. AWS keeps only the end
// of it.
type Console struct {
	Text string `json:"text"`
	// Updated is how old the text is. Except for newer types, that is often when
	// the instance has started.
	Updated *time.Time `json:"updated"`
}

// Console returns the console output of an instance.
func (s *Service) Console(ctx context.Context, stageID, id string) (Console, error) {
	c, err := s.client(stageID)
	if err != nil {
		return Console{}, err
	}
	out, err := c.ec2.GetConsoleOutput(ctx, &ec2.GetConsoleOutputInput{InstanceId: &id, Latest: aws.Bool(true)})
	var refused smithy.APIError
	if errors.As(err, &refused) && refused.ErrorCode() != unauthorized {
		// Only types with the Nitro system know the latest output, and perhaps not
		// in every state.
		out, err = c.ec2.GetConsoleOutput(ctx, &ec2.GetConsoleOutputInput{InstanceId: &id})
	}
	if err != nil {
		return Console{}, err
	}
	text, err := base64.StdEncoding.DecodeString(aws.ToString(out.Output))
	if err != nil {
		return Console{}, err
	}
	return Console{Text: strings.ToValidUTF8(string(text), "\uFFFD"), Updated: out.Timestamp}, nil
}

// unauthorized is the code of the error for a missing permission.
const unauthorized = "UnauthorizedOperation"
