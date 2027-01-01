// Package consumers tells which Lambda functions read from a queue or a stream.
package consumers

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/lambda"
)

// API is what Read needs from Lambda.
type API interface {
	ListEventSourceMappings(context.Context, *lambda.ListEventSourceMappingsInput, ...func(*lambda.Options)) (*lambda.ListEventSourceMappingsOutput, error)
}

// Consumer is a Lambda function that reads from a queue or a stream.
type Consumer struct {
	ARN       string `json:"arn"`
	Name      string `json:"name"`
	BatchSize int    `json:"batchSize"`
	// Disabled is true if the function does not read at the moment.
	Disabled bool `json:"disabled"`
}

// Read returns the consumers of everything in an account, by the ARN of the queue
// or the stream.
func Read(ctx context.Context, client API) (map[string][]Consumer, error) {
	found := map[string][]Consumer{}
	pages := lambda.NewListEventSourceMappingsPaginator(client, &lambda.ListEventSourceMappingsInput{})
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return nil, err
		}
		for _, m := range page.EventSourceMappings {
			// The ARN of a function has seven parts, a version or an alias may follow.
			parts := strings.Split(aws.ToString(m.FunctionArn), ":")
			if len(parts) < 7 {
				continue
			}
			state := aws.ToString(m.State)
			source := aws.ToString(m.EventSourceArn)
			found[source] = append(found[source], Consumer{
				ARN: strings.Join(parts[:7], ":"), Name: parts[6], BatchSize: int(aws.ToInt32(m.BatchSize)),
				Disabled: state == "Disabled" || state == "Disabling",
			})
		}
	}
	for source, all := range found {
		slices.SortFunc(all, func(a, b Consumer) int {
			return cmp.Or(strings.Compare(a.Name, b.Name), strings.Compare(a.ARN, b.ARN), enabledFirst(a, b))
		})
		// Several aliases of a function may read from the same place.
		found[source] = slices.CompactFunc(all, func(a, b Consumer) bool { return a.ARN == b.ARN })
	}
	return found, nil
}

func enabledFirst(a, b Consumer) int {
	switch {
	case a.Disabled == b.Disabled:
		return 0
	case b.Disabled:
		return -1
	default:
		return 1
	}
}
