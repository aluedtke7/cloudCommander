package apigateway

import (
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

// TargetKind says what answers the calls of a route.
type TargetKind string

const (
	TargetLambda        TargetKind = "lambda"
	TargetStepFunctions TargetKind = "stepfunctions"
	TargetSQS           TargetKind = "sqs"
	// TargetService is another service of AWS.
	TargetService TargetKind = "service"
	TargetHTTP    TargetKind = "http"
	// TargetPrivate is something in a VPC, such as a load balancer.
	TargetPrivate TargetKind = "private"
	// TargetMock means that API Gateway answers itself.
	TargetMock TargetKind = "mock"
)

// Target is what answers the calls of a route.
type Target struct {
	Kind TargetKind `json:"kind"`
	// Name is a short form, such as the name of a function or the host of a URL.
	Name string `json:"name"`
	// ARN is empty if there is none, or if the API does not tell.
	ARN string `json:"arn"`
	// URL has no query and no password, as they may be confidential.
	URL string `json:"url"`
}

// integration is how an API of any kind describes a target.
type integration struct {
	kind string // such as AWS_PROXY
	uri  string
	// subtype names a service and an action, for some of an HTTP API.
	subtype string
	private bool
	// balancer is the ARN of a load balancer in a VPC, if the URI does not name it.
	balancer string
	// texts may mention the resource that a service works with.
	texts []string
}

// sortedValues returns the values of maps in an order that stays the same.
func sortedValues(all ...map[string]string) []string {
	var values []string
	for _, m := range all {
		for _, key := range slices.Sorted(maps.Keys(m)) {
			values = append(values, m[key])
		}
	}
	return values
}

var (
	functionARN = regexp.MustCompile(`arn:[^:/]+:lambda:[^:/]+:\d+:function:([^:/]+)(?::[^:/]+)?`)
	machineARN  = regexp.MustCompile(`arn:[^:"']+:states:[^:"']+:\d+:stateMachine:([\w-]+)`)
	// serviceURI is for everything of AWS but HTTP APIs, such as
	// arn:aws:apigateway:eu-central-1:sqs:path/111122223333/orders.
	serviceURI = regexp.MustCompile(`^arn:([^:]+):apigateway:([^:]+):([^:]+):(?:path|action)/(.*)$`)
	queuePath  = regexp.MustCompile(`^/?(\d+)/([\w.-]+)`)
	queueURL   = regexp.MustCompile(`https://sqs\.([^./]+)\.amazonaws\.com[^/]*/(\d+)/([\w.-]+)`)
	variable   = regexp.MustCompile(`\$\{stageVariables\.(\w+)\}`)
)

// newTarget describes a target. Its parts may depend on variables of the stage.
func newTarget(i integration, variables map[string]string) Target {
	resolve := func(text string) string {
		return variable.ReplaceAllStringFunc(text, func(found string) string {
			if value, ok := variables[variable.FindStringSubmatch(found)[1]]; ok {
				return value
			}
			return found
		})
	}
	uri := resolve(i.uri)
	texts := make([]string, len(i.texts))
	for k, text := range i.texts {
		texts[k] = resolve(text)
	}
	switch {
	case i.kind == "MOCK":
		return Target{Kind: TargetMock}
	case i.private:
		return privateTarget(uri, resolve(i.balancer))
	case strings.HasPrefix(i.kind, "HTTP"):
		return httpTarget(TargetHTTP, uri)
	}
	if found := functionARN.FindStringSubmatch(uri); found != nil {
		if variable.MatchString(found[0]) {
			return Target{Kind: TargetLambda, Name: found[1]} // the stage lacks the variable
		}
		return Target{Kind: TargetLambda, Name: found[1], ARN: found[0]}
	}
	service, _, _ := strings.Cut(i.subtype, "-")
	parts := serviceURI.FindStringSubmatch(uri)
	if parts != nil {
		service = parts[3][strings.LastIndex(parts[3], ".")+1:]
	}
	switch strings.ToLower(service) {
	case "states", "stepfunctions":
		return machineTarget(texts)
	case "sqs":
		return queueTarget(parts, texts)
	}
	return Target{Kind: TargetService, Name: service}
}

func machineTarget(texts []string) Target {
	for _, text := range texts {
		if found := machineARN.FindStringSubmatch(text); found != nil {
			return Target{Kind: TargetStepFunctions, Name: found[1], ARN: found[0]}
		}
	}
	return Target{Kind: TargetStepFunctions}
}

// queueTarget finds the queue in the parts of a URI, or else in a parameter.
func queueTarget(parts, texts []string) Target {
	arn := func(partition, region, account, name string) Target {
		return Target{Kind: TargetSQS, Name: name, ARN: strings.Join([]string{"arn", partition, "sqs", region, account, name}, ":")}
	}
	if parts != nil {
		if found := queuePath.FindStringSubmatch(parts[4]); found != nil {
			return arn(parts[1], parts[2], found[1], found[2])
		}
	}
	for _, text := range texts {
		if plain, err := url.QueryUnescape(text); err == nil {
			text = plain
		}
		if found := queueURL.FindStringSubmatch(text); found != nil {
			partition := "aws"
			if inChina(found[1]) {
				partition = "aws-cn"
			}
			return arn(partition, found[1], found[2], found[3])
		}
	}
	return Target{Kind: TargetSQS}
}

func privateTarget(uri, balancer string) Target {
	arn := balancer
	if strings.HasPrefix(uri, "arn:") {
		arn = uri
	}
	if arn == "" {
		return httpTarget(TargetPrivate, uri)
	}
	t := Target{Kind: TargetPrivate, ARN: arn, Name: arn[strings.LastIndex(arn, "/")+1:]}
	// Such as listener/app/name/id/id or loadbalancer/net/name/id.
	if parts := strings.Split(arn, "/"); strings.Contains(arn, ":elasticloadbalancing:") && len(parts) > 3 {
		t.Name = parts[2]
	}
	return t
}

func httpTarget(kind TargetKind, address string) Target {
	// A variable in place of the host is no valid URL.
	if u, err := url.Parse(address); err == nil && u.Host != "" {
		u.User, u.RawQuery, u.Fragment = nil, "", ""
		// Braces of parameters stay as they are, such as /orders/{id}.
		return Target{Kind: kind, Name: u.Host, URL: u.Scheme + "://" + u.Host + u.Path}
	}
	return Target{Kind: kind}
}
