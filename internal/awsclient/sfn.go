package awsclient

import (
	"context"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sfn"
)

// StepFunctions has what the app uses of Step Functions.
type StepFunctions struct {
	listStateMachines                call[sfn.ListStateMachinesInput, sfn.ListStateMachinesOutput, sfn.Options]
	describeStateMachine             call[sfn.DescribeStateMachineInput, sfn.DescribeStateMachineOutput, sfn.Options]
	listExecutions                   call[sfn.ListExecutionsInput, sfn.ListExecutionsOutput, sfn.Options]
	describeExecution                call[sfn.DescribeExecutionInput, sfn.DescribeExecutionOutput, sfn.Options]
	describeStateMachineForExecution call[sfn.DescribeStateMachineForExecutionInput, sfn.DescribeStateMachineForExecutionOutput, sfn.Options]
	getExecutionHistory              call[sfn.GetExecutionHistoryInput, sfn.GetExecutionHistoryOutput, sfn.Options]
	startExecution                   call[sfn.StartExecutionInput, sfn.StartExecutionOutput, sfn.Options]
	stopExecution                    call[sfn.StopExecutionInput, sfn.StopExecutionOutput, sfn.Options]
	redriveExecution                 call[sfn.RedriveExecutionInput, sfn.RedriveExecutionOutput, sfn.Options]
	describeMapRun                   call[sfn.DescribeMapRunInput, sfn.DescribeMapRunOutput, sfn.Options]
}

// NewStepFunctions returns a client that gets its credentials from config.
func NewStepFunctions(config aws.Config) StepFunctions {
	client := sfn.NewFromConfig(config)
	return StepFunctions{
		listStateMachines:                client.ListStateMachines,
		describeStateMachine:             client.DescribeStateMachine,
		listExecutions:                   client.ListExecutions,
		describeExecution:                client.DescribeExecution,
		describeStateMachineForExecution: client.DescribeStateMachineForExecution,
		getExecutionHistory:              client.GetExecutionHistory,
		startExecution:                   client.StartExecution,
		stopExecution:                    client.StopExecution,
		redriveExecution:                 client.RedriveExecution,
		describeMapRun:                   client.DescribeMapRun,
	}
}

func (c StepFunctions) ListStateMachines(ctx context.Context, in *sfn.ListStateMachinesInput, options ...func(*sfn.Options)) (*sfn.ListStateMachinesOutput, error) {
	return c.listStateMachines(ctx, in, options...)
}

func (c StepFunctions) DescribeStateMachine(ctx context.Context, in *sfn.DescribeStateMachineInput, options ...func(*sfn.Options)) (*sfn.DescribeStateMachineOutput, error) {
	return c.describeStateMachine(ctx, in, options...)
}

func (c StepFunctions) ListExecutions(ctx context.Context, in *sfn.ListExecutionsInput, options ...func(*sfn.Options)) (*sfn.ListExecutionsOutput, error) {
	return c.listExecutions(ctx, in, options...)
}

func (c StepFunctions) DescribeExecution(ctx context.Context, in *sfn.DescribeExecutionInput, options ...func(*sfn.Options)) (*sfn.DescribeExecutionOutput, error) {
	return c.describeExecution(ctx, in, options...)
}

func (c StepFunctions) DescribeStateMachineForExecution(ctx context.Context, in *sfn.DescribeStateMachineForExecutionInput, options ...func(*sfn.Options)) (*sfn.DescribeStateMachineForExecutionOutput, error) {
	return c.describeStateMachineForExecution(ctx, in, options...)
}

func (c StepFunctions) GetExecutionHistory(ctx context.Context, in *sfn.GetExecutionHistoryInput, options ...func(*sfn.Options)) (*sfn.GetExecutionHistoryOutput, error) {
	return c.getExecutionHistory(ctx, in, options...)
}

func (c StepFunctions) StartExecution(ctx context.Context, in *sfn.StartExecutionInput, options ...func(*sfn.Options)) (*sfn.StartExecutionOutput, error) {
	return c.startExecution(ctx, in, options...)
}

func (c StepFunctions) StopExecution(ctx context.Context, in *sfn.StopExecutionInput, options ...func(*sfn.Options)) (*sfn.StopExecutionOutput, error) {
	return c.stopExecution(ctx, in, options...)
}

func (c StepFunctions) RedriveExecution(ctx context.Context, in *sfn.RedriveExecutionInput, options ...func(*sfn.Options)) (*sfn.RedriveExecutionOutput, error) {
	return c.redriveExecution(ctx, in, options...)
}

func (c StepFunctions) DescribeMapRun(ctx context.Context, in *sfn.DescribeMapRunInput, options ...func(*sfn.Options)) (*sfn.DescribeMapRunOutput, error) {
	return c.describeMapRun(ctx, in, options...)
}
