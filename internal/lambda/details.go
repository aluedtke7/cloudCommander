package lambda

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/lambda"
	"github.com/aws/aws-sdk-go-v2/service/lambda/types"
)

// Details is a function with what belongs to it.
type Details struct {
	Function Function    `json:"function"`
	State    types.State `json:"state"`
	// Update says how the latest change of the function is doing.
	Update types.LastUpdateStatus `json:"update"`
	// Reason explains a state or an update that is not fine.
	Reason string `json:"reason"`
	// DeadLetter is the ARN of the queue or topic for events that failed.
	DeadLetter string    `json:"deadLetter"`
	Aliases    []Alias   `json:"aliases"`
	Triggers   []Trigger `json:"triggers"`
	// The errors say why parts are missing. Each needs a permission of its own.
	AliasesError  string `json:"aliasesError"`
	TriggersError string `json:"triggersError"`
}

// Alias is a name for a version.
type Alias struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// Trigger is something that may invoke a function. Schedules of the EventBridge
// Scheduler and callers with an IAM role are not known to Lambda.
type Trigger struct {
	Service  string `json:"service"` // such as "sqs"
	Name     string `json:"name"`
	ARN      string `json:"arn"`
	Disabled bool   `json:"disabled"`
}

// Details returns a function with its aliases and triggers.
func (s *Service) Details(ctx context.Context, stageID, name string) (Details, error) {
	c, err := s.client(stageID)
	if err != nil {
		return Details{}, err
	}
	out, err := c.lambda.GetFunctionConfiguration(ctx, &lambda.GetFunctionConfigurationInput{FunctionName: &name})
	if err != nil {
		return Details{}, err
	}
	d := Details{
		Function: configured(out),
		State:    out.State, Update: out.LastUpdateStatus,
		Reason: cmp.Or(aws.ToString(out.StateReason), aws.ToString(out.LastUpdateStatusReason)),
	}
	if out.DeadLetterConfig != nil {
		d.DeadLetter = aws.ToString(out.DeadLetterConfig.TargetArn)
	}
	if d.Aliases, err = aliases(ctx, c.lambda, name); err != nil {
		d.AliasesError = err.Error()
	}
	if d.Triggers, err = triggers(ctx, c.lambda, name, d.Aliases); err != nil {
		d.TriggersError = err.Error()
	}
	return d, ctx.Err()
}

// configured turns the answer about a single function into the same as in a list.
func configured(out *lambda.GetFunctionConfigurationOutput) Function {
	return newFunction(types.FunctionConfiguration{
		FunctionArn: out.FunctionArn, FunctionName: out.FunctionName, Description: out.Description, Runtime: out.Runtime,
		PackageType: out.PackageType, Architectures: out.Architectures, Handler: out.Handler, MemorySize: out.MemorySize,
		Timeout: out.Timeout, Role: out.Role, LoggingConfig: out.LoggingConfig, LastModified: out.LastModified,
	})
}

func aliases(ctx context.Context, client lambdaAPI, function string) ([]Alias, error) {
	found := []Alias{}
	pages := lambda.NewListAliasesPaginator(client, &lambda.ListAliasesInput{FunctionName: &function})
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return found, err
		}
		for _, a := range page.Aliases {
			found = append(found, Alias{Name: aws.ToString(a.Name), Version: aws.ToString(a.FunctionVersion)})
		}
	}
	return found, nil
}

// parallelCalls stays well below the 15 requests per second AWS allows.
const parallelCalls = 4

// triggers looks at the function and at each alias, because each can have its
// own. It returns what it has found, even if there is an error.
func triggers(ctx context.Context, client lambdaAPI, function string, aliases []Alias) ([]Trigger, error) {
	qualifiers := []string{""}
	for _, alias := range aliases {
		qualifiers = append(qualifiers, alias.Name)
	}
	var (
		mu     sync.Mutex
		wg     sync.WaitGroup
		found  = []Trigger{}
		failed error
		slots  = make(chan struct{}, parallelCalls)
	)
	for _, qualifier := range qualifiers {
		for _, read := range []func(context.Context, lambdaAPI, string, string) ([]Trigger, error){eventSources, permitted} {
			wg.Go(func() {
				slots <- struct{}{}
				defer func() { <-slots }()
				some, err := read(ctx, client, function, qualifier)
				mu.Lock()
				defer mu.Unlock()
				found, failed = append(found, some...), cmp.Or(failed, err)
			})
		}
	}
	wg.Wait()
	slices.SortFunc(found, func(a, b Trigger) int {
		return cmp.Or(strings.Compare(a.Service, b.Service), strings.Compare(a.Name, b.Name), strings.Compare(a.ARN, b.ARN), compareBool(a.Disabled, b.Disabled))
	})
	// An enabled one comes first and hides the same one that is disabled.
	return slices.CompactFunc(found, func(a, b Trigger) bool { return a.Service == b.Service && a.ARN == b.ARN }), failed
}

func compareBool(a, b bool) int {
	switch {
	case a == b:
		return 0
	case b:
		return -1
	default:
		return 1
	}
}

// eventSources returns the queues and streams that Lambda itself reads from.
func eventSources(ctx context.Context, client lambdaAPI, function, qualifier string) ([]Trigger, error) {
	if qualifier != "" {
		function += ":" + qualifier
	}
	var found []Trigger
	pages := lambda.NewListEventSourceMappingsPaginator(client, &lambda.ListEventSourceMappingsInput{FunctionName: &function})
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return found, err
		}
		for _, m := range page.EventSourceMappings {
			state := aws.ToString(m.State)
			t := newTrigger("kafka", aws.ToString(m.EventSourceArn))
			t.Disabled = state == "Disabled" || state == "Disabling"
			found = append(found, t)
		}
	}
	return found, nil
}

// newTrigger takes the service from the ARN, if there is one.
func newTrigger(service, arn string) Trigger {
	if parts := strings.Split(arn, ":"); len(parts) > 5 && parts[2] != "execute-api" {
		service = parts[2]
	}
	return Trigger{Service: service, Name: sourceName(arn), ARN: arn}
}

// sourceName is the part of an ARN that a user knows the resource by.
func sourceName(arn string) string {
	parts := strings.SplitN(arn, ":", 6)
	if len(parts) < 6 {
		return arn
	}
	service, resource := parts[2], strings.TrimSuffix(parts[5], ":*")
	kind, name, ok := strings.Cut(resource, "/")
	switch service {
	case "execute-api":
		return kind // the ID of the API, before the stage and path
	case "dynamodb", "kafka":
		name, _, _ = strings.Cut(name, "/")
	case "logs":
		return strings.TrimPrefix(resource, "log-group:")
	}
	if !ok {
		return resource
	}
	return name
}

// permitted returns the AWS services that the policy of a function allows to
// invoke it.
func permitted(ctx context.Context, client lambdaAPI, function, qualifier string) ([]Trigger, error) {
	input := &lambda.GetPolicyInput{FunctionName: &function}
	if qualifier != "" {
		input.Qualifier = &qualifier
	}
	out, err := client.GetPolicy(ctx, input)
	var none *types.ResourceNotFoundException
	if errors.As(err, &none) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return policyTriggers(aws.ToString(out.Policy))
}

// oneOrMore is a list that a policy may write as a single value.
type oneOrMore[T any] []T

func (l *oneOrMore[T]) UnmarshalJSON(data []byte) error {
	var one T
	if json.Unmarshal(data, &one) == nil {
		*l = oneOrMore[T]{one}
		return nil
	}
	return json.Unmarshal(data, (*[]T)(l))
}

type statement struct {
	Effect string
	// Principal is "*" or has the services.
	Principal json.RawMessage
	Condition map[string]map[string]oneOrMore[string]
}

func policyTriggers(policy string) ([]Trigger, error) {
	var document struct{ Statement oneOrMore[statement] }
	if err := json.Unmarshal([]byte(policy), &document); err != nil {
		return nil, err
	}
	var found []Trigger
	for _, s := range document.Statement {
		var principal struct{ Service oneOrMore[string] }
		if s.Effect != "Allow" || json.Unmarshal(s.Principal, &principal) != nil {
			continue
		}
		for _, host := range principal.Service {
			service, _, _ := strings.Cut(host, ".")
			sources := s.sources()
			if len(sources) == 0 {
				found = append(found, Trigger{Service: service})
			}
			for _, arn := range sources {
				found = append(found, newTrigger(service, arn))
			}
		}
	}
	return found, nil
}

// sources returns the ARNs the statement is limited to.
func (s statement) sources() (arns []string) {
	for _, condition := range s.Condition {
		for key, values := range condition {
			if strings.EqualFold(key, "aws:SourceArn") {
				arns = append(arns, values...)
			}
		}
	}
	return arns
}
