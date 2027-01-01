package stepfunctions

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/aluedtke7/cloudCommander/internal/uses"
)

// TableReferences returns the tables of DynamoDB that the steps of the state
// machines in a stage work with. It misses those whose name is only known at run
// time. If some state machines cannot be read, it returns the others together with
// an error.
//
//wails:ignore
func (s *Service) TableReferences(ctx context.Context, stageID string, names uses.Names) ([]uses.Reference, error) {
	client, err := s.client(stageID)
	if err != nil {
		return nil, err
	}
	machines, err := s.StateMachines(ctx, stageID)
	if err != nil {
		return nil, err
	}
	var found []uses.Reference
	var errs []error
	for _, machine := range machines {
		current, err := s.current(ctx, client, machine.ARN)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", machine.Name, err))
			continue
		}
		for _, use := range tablesIn(current.definition) {
			if table, ok := names.Find(use.table); ok {
				found = append(found, uses.Reference{Kind: uses.StateMachine, ARN: machine.ARN, Name: machine.Name, Variable: use.state, Value: table})
			}
		}
	}
	return found, errors.Join(errs...)
}

// tableUse is a step that works with a table.
type tableUse struct{ state, table string }

// tablesIn finds the steps that call DynamoDB, also inside of maps and branches.
func tablesIn(definition string) []tableUse {
	var content any
	if json.Unmarshal([]byte(definition), &content) != nil {
		return nil
	}
	var found []tableUse
	var visit func(value any, state string)
	visit = func(value any, state string) {
		switch value := value.(type) {
		case []any:
			for _, inner := range value {
				visit(inner, state)
			}
		case map[string]any:
			if resource, _ := value["Resource"].(string); strings.Contains(resource, ":dynamodb:") {
				for _, arguments := range []any{value["Parameters"], value["Arguments"]} {
					for _, table := range tableNames(arguments) {
						found = append(found, tableUse{state, table})
					}
				}
				return
			}
			for _, key := range slices.Sorted(maps.Keys(value)) {
				if states, ok := value[key].(map[string]any); ok && key == "States" {
					for _, name := range slices.Sorted(maps.Keys(states)) {
						visit(states[name], name)
					}
					continue
				}
				visit(value[key], state)
			}
		}
	}
	visit(content, "")
	return found
}

// tableNames finds the tables in the arguments of a call. Some calls work with
// several.
func tableNames(arguments any) (found []string) {
	switch arguments := arguments.(type) {
	case []any:
		for _, inner := range arguments {
			found = append(found, tableNames(inner)...)
		}
	case map[string]any:
		for _, key := range slices.Sorted(maps.Keys(arguments)) {
			value := arguments[key]
			if table, ok := value.(string); ok && key == "TableName" {
				found = append(found, table)
			} else if requests, ok := value.(map[string]any); ok && key == "RequestItems" { // by table
				found = append(found, slices.Sorted(maps.Keys(requests))...)
			} else {
				found = append(found, tableNames(value)...)
			}
		}
	}
	return found
}
