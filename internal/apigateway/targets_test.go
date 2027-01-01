package apigateway

import "testing"

func TestTargets(t *testing.T) {
	const (
		machine  = "arn:aws:states:eu-central-1:111122223333:stateMachine:order-processing"
		queue    = "arn:aws:sqs:eu-central-1:111122223333:orders.fifo"
		listener = "arn:aws:elasticloadbalancing:eu-central-1:111122223333:listener/app/shop/50dc6c495c0c9188/f2f7dc8efc522ab2"
		balancer = "arn:aws:elasticloadbalancing:eu-central-1:111122223333:loadbalancer/net/inner/50dc6c495c0c9188"
		cloudMap = "arn:aws:servicediscovery:eu-central-1:111122223333:service/srv-1"
		service  = "arn:aws:apigateway:eu-central-1:"
	)
	for name, test := range map[string]struct {
		integration integration
		want        Target
	}{
		"function of a REST API":     {integration{kind: "AWS_PROXY", uri: invoke + "check/invocations"}, Target{TargetLambda, "check", functions + "check", ""}},
		"alias":                      {integration{kind: "AWS", uri: invoke + "check:live/invocations"}, Target{TargetLambda, "check", functions + "check:live", ""}},
		"function in a variable":     {integration{kind: "AWS_PROXY", uri: invoke + "${stageVariables.function}/invocations"}, Target{TargetLambda, "blue", functions + "blue", ""}},
		"unknown variable":           {integration{kind: "AWS_PROXY", uri: invoke + "${stageVariables.other}/invocations"}, Target{TargetLambda, "${stageVariables.other}", "", ""}},
		"execution of a REST API":    {integration{kind: "AWS", uri: service + "states:action/StartExecution", texts: []string{"x", `{"stateMachineArn": "` + machine + `"}`}}, Target{TargetStepFunctions, "order-processing", machine, ""}},
		"execution of an HTTP API":   {integration{kind: "AWS_PROXY", subtype: "StepFunctions-StartExecution", texts: []string{machine}}, Target{TargetStepFunctions, "order-processing", machine, ""}},
		"execution from the request": {integration{kind: "AWS", uri: service + "states:action/StartExecution"}, Target{Kind: TargetStepFunctions}},
		"queue in the path":          {integration{kind: "AWS", uri: service + "sqs:path/111122223333/orders.fifo"}, Target{TargetSQS, "orders.fifo", queue, ""}},
		"queue of an HTTP API":       {integration{kind: "AWS_PROXY", subtype: "SQS-SendMessage", texts: []string{"$request.body", "https://sqs.eu-central-1.amazonaws.com/111122223333/orders.fifo"}}, Target{TargetSQS, "orders.fifo", queue, ""}},
		"queue in a parameter":       {integration{kind: "AWS", uri: service + "sqs:action/SendMessage", texts: []string{"'https%3A%2F%2Fsqs.eu-central-1.amazonaws.com%2F111122223333%2Forders.fifo'"}}, Target{TargetSQS, "orders.fifo", queue, ""}},
		"queue in China":             {integration{kind: "AWS_PROXY", subtype: "SQS-SendMessage", texts: []string{"https://sqs.cn-north-1.amazonaws.com.cn/111122223333/orders"}}, Target{TargetSQS, "orders", "arn:aws-cn:sqs:cn-north-1:111122223333:orders", ""}},
		"queue from the request":     {integration{kind: "AWS", uri: service + "sqs:action/SendMessage"}, Target{Kind: TargetSQS}},
		"another service":            {integration{kind: "AWS", uri: service + "bucket.s3:path/key"}, Target{Kind: TargetService, Name: "s3"}},
		"another service, HTTP API":  {integration{kind: "AWS_PROXY", subtype: "EventBridge-PutEvents"}, Target{Kind: TargetService, Name: "EventBridge"}},
		"URL":                        {integration{kind: "HTTP", uri: "https://me:secret@example.com:8443/orders/{id}?key=secret#x"}, Target{TargetHTTP, "example.com:8443", "", "https://example.com:8443/orders/{id}"}},
		"host in a variable":         {integration{kind: "HTTP_PROXY", uri: "https://${stageVariables.host}/x"}, Target{TargetHTTP, "blue.example.com", "", "https://blue.example.com/x"}},
		"listener":                   {integration{kind: "HTTP_PROXY", private: true, uri: listener}, Target{TargetPrivate, "shop", listener, ""}},
		"balancer of a REST API":     {integration{kind: "HTTP_PROXY", private: true, uri: "http://inner.example.com/x", balancer: balancer}, Target{TargetPrivate, "inner", balancer, ""}},
		"private URL":                {integration{kind: "HTTP_PROXY", private: true, uri: "http://inner.example.com/x"}, Target{TargetPrivate, "inner.example.com", "", "http://inner.example.com/x"}},
		"Cloud Map":                  {integration{kind: "HTTP_PROXY", private: true, uri: cloudMap}, Target{TargetPrivate, "srv-1", cloudMap, ""}},
		"mock":                       {integration{kind: "MOCK"}, Target{Kind: TargetMock}},
	} {
		if got := newTarget(test.integration, map[string]string{"function": "blue", "host": "blue.example.com"}); got != test.want {
			t.Errorf("%s = %+v, want %+v", name, got, test.want)
		}
	}
}
