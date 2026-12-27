package stepfunctions

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Flow is a state machine, or the part inside a Map or Parallel state.
type Flow struct {
	StartAt string `json:"startAt"`
	// States are in the order they usually run.
	States []State `json:"states"`
}

// State is a step of a state machine. Its name is unique, even across nested
// flows.
type State struct {
	Name string `json:"name"`
	Type string `json:"type"`
	// Service is what a Task calls, such as "ecs" or "lambda".
	Service string `json:"service"`
	// Action is the called operation, such as "runTask.sync".
	Action string `json:"action"`
	// Function is the Lambda function a Task invokes, if the definition names it.
	Function string       `json:"function"`
	Next     []Transition `json:"next"`
	// Flows are the branches of a Parallel state or the body of a Map state.
	Flows []Flow `json:"flows"`
	// Distributed is true for a Map state with its own execution per item.
	Distributed bool `json:"distributed"`

	retries bool
}

// Transition leads to another state of the same flow.
type Transition struct {
	To   string         `json:"to"`
	Kind TransitionKind `json:"kind"`
}

// TransitionKind says when a transition is taken.
type TransitionKind string

const (
	TransitionNext   TransitionKind = "next"
	TransitionChoice TransitionKind = "choice"
	TransitionCatch  TransitionKind = "catch"
)

// definition is the part of the Amazon States Language the app needs.
type definition struct {
	StartAt string
	States  map[string]stateDefinition
}

type stateDefinition struct {
	Type     string
	Resource string
	Next     string
	Default  string
	Choices  []struct{ Next string }
	Catch    []struct{ Next string }
	Retry    []json.RawMessage
	// Parameters and Arguments are the same in the two query languages.
	Parameters json.RawMessage
	Arguments  json.RawMessage
	Branches   []definition
	// Iterator is the old name of ItemProcessor.
	Iterator      *definition
	ItemProcessor *struct {
		definition
		ProcessorConfig struct{ Mode string }
	}
}

func parseFlow(text string) (Flow, error) {
	var d definition
	if err := json.Unmarshal([]byte(text), &d); err != nil {
		return Flow{}, fmt.Errorf("read the definition: %w", err)
	}
	return d.flow(), nil
}

func (d definition) flow() Flow {
	flow := Flow{StartAt: d.StartAt, States: []State{}}
	for _, name := range d.order() {
		flow.States = append(flow.States, d.States[name].state(name))
	}
	return flow
}

func (s stateDefinition) state(name string) State {
	state := State{Name: name, Type: s.Type, Next: s.transitions(), Flows: s.flows(), retries: len(s.Retry) > 0}
	state.Service, state.Action = parseResource(s.Resource)
	state.Function = s.function(state)
	state.Distributed = s.ItemProcessor != nil && s.ItemProcessor.ProcessorConfig.Mode == "DISTRIBUTED"
	return state
}

// function returns the Lambda function a Task invokes. It is empty if the name
// comes from the input.
func (s stateDefinition) function(state State) string {
	if !state.invokesFunction() {
		return ""
	}
	if state.Action == "" {
		return unqualified(s.Resource)
	}
	for _, values := range []json.RawMessage{s.Parameters, s.Arguments} {
		var parameters struct{ FunctionName string }
		// The arguments may be an expression instead of an object.
		if json.Unmarshal(values, &parameters) == nil && isInvoke(state.Action) && !strings.HasPrefix(parameters.FunctionName, "{%") && parameters.FunctionName != "" {
			return unqualified(parameters.FunctionName)
		}
	}
	return ""
}

// transitions lists every state that can follow once, the usual one first.
func (s stateDefinition) transitions() []Transition {
	all := []Transition{{s.Next, TransitionNext}}
	for _, c := range s.Choices {
		all = append(all, Transition{c.Next, TransitionChoice})
	}
	all = append(all, Transition{s.Default, TransitionChoice})
	for _, c := range s.Catch {
		all = append(all, Transition{c.Next, TransitionCatch})
	}
	unique := []Transition{}
	for _, t := range all {
		if t.To != "" && !slices.ContainsFunc(unique, func(u Transition) bool { return u.To == t.To }) {
			unique = append(unique, t)
		}
	}
	return unique
}

// flows returns what runs inside of a Parallel or Map state.
func (s stateDefinition) flows() []Flow {
	flows := []Flow{}
	for _, b := range s.Branches {
		flows = append(flows, b.flow())
	}
	if s.Iterator != nil {
		flows = append(flows, s.Iterator.flow())
	}
	if s.ItemProcessor != nil {
		flows = append(flows, s.ItemProcessor.flow())
	}
	return flows
}

// order returns the names of all states so that a state comes after the ones
// that lead to it, as far as loops allow.
func (d definition) order() []string {
	seen := map[string]bool{}
	var done []string
	var visit func(name string)
	visit = func(name string) {
		s, ok := d.States[name]
		if !ok || seen[name] {
			return
		}
		seen[name] = true
		// The last one visited comes first in the result.
		for _, t := range slices.Backward(s.transitions()) {
			visit(t.To)
		}
		done = append(done, name)
	}
	visit(d.StartAt)
	slices.Reverse(done)
	for _, name := range slices.Sorted(maps.Keys(d.States)) {
		if !seen[name] { // unreachable
			done = append(done, name)
		}
	}
	return done
}

// parseResource splits the resource of a Task, for example
// arn:aws:states:::ecs:runTask.sync or the ARN of a Lambda function.
func parseResource(arn string) (service, action string) {
	parts := strings.Split(arn, ":")
	if len(parts) < 6 {
		return "", ""
	}
	if parts[2] != "states" {
		return parts[2], ""
	}
	rest := parts[5:]
	if rest[0] == "aws-sdk" {
		rest = rest[1:]
	}
	if len(rest) < 2 {
		return rest[0], "" // an activity
	}
	return rest[0], strings.Join(rest[1:], ":")
}

func (s State) startsTasks() bool {
	return s.Service == "ecs" && strings.HasPrefix(s.Action, "runTask")
}

func (s State) startsExecution() bool { return startsExecution(s.Service, s.Action) }

// startsExecution knows both ways to start a state machine: the optimised
// integration and the one for the AWS SDK.
func startsExecution(service, action string) bool {
	return (service == "states" || service == "sfn") && strings.HasPrefix(action, "startExecution")
}

// find returns the state with the given name, at any depth.
func (f Flow) find(name string) (State, bool) {
	for _, s := range f.States {
		if s.Name == name {
			return s, true
		}
		for _, inner := range s.Flows {
			if found, ok := inner.find(name); ok {
				return found, true
			}
		}
	}
	return State{}, false
}

// around returns the innermost flow that contains the state directly.
func (f Flow) around(name string) (Flow, bool) {
	for _, s := range f.States {
		if s.Name == name {
			return f, true
		}
		for _, inner := range s.Flows {
			if found, ok := inner.around(name); ok {
				return found, true
			}
		}
	}
	return Flow{}, false
}

// waits reports whether a Task lasts as long as the job it starts.
func (s State) waits() bool { return strings.Contains(s.Action, ".") }

// perRun returns the states for which starts is true, as they do their job each
// time the flow runs. It is exact if every run does so once in each of them.
func (f Flow) perRun(starts func(State) bool) (states []State, exact bool) {
	exact = true
	for _, s := range f.States {
		inner, innerExact := []State(nil), true
		for _, flow := range s.Flows {
			found, ok := flow.perRun(starts)
			inner = append(inner, found...)
			innerExact = innerExact && ok
		}
		states = append(states, inner...)
		if starts(s) {
			states = append(states, s)
			exact = exact && !s.retries
		}
		if !innerExact || (len(inner) > 0 && s.Type == "Map") {
			exact = false
		}
		// Somewhere the flow may take another path.
		if len(s.Next) > 1 {
			exact = false
		}
	}
	if len(states) == 0 {
		return nil, true
	}
	return states, exact
}
