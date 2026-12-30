package ecs

import (
	"context"
	"encoding/json"
	"reflect"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ecs"
	"github.com/aws/aws-sdk-go-v2/service/ecs/types"
)

// maxRevisions is how many revisions of a task definition the user can choose
// from. AWS returns them at once.
const maxRevisions = 100

// Revisions returns the latest active revisions of a task definition as
// family:revision, newest first.
func (s *Service) Revisions(ctx context.Context, stageID, family string) ([]string, error) {
	c, err := s.client(stageID)
	if err != nil {
		return nil, err
	}
	out, err := c.ecs.ListTaskDefinitions(ctx, &ecs.ListTaskDefinitionsInput{
		FamilyPrefix: &family, Sort: types.SortOrderDesc, MaxResults: aws.Int32(maxRevisions),
	})
	if err != nil {
		return nil, err
	}
	names := []string{}
	for _, arn := range out.TaskDefinitionArns {
		names = append(names, afterSlash(arn))
	}
	return names, nil
}

// Revision is what a revision of a task definition says.
type Revision struct {
	Registered   *time.Time `json:"registered"`
	RegisteredBy string     `json:"registeredBy"`
	// Content is JSON. Containers, variables and secrets are listed by their
	// names, so that two revisions are easy to compare.
	Content string `json:"content"`
}

// Revision returns a revision of a task definition.
func (s *Service) Revision(ctx context.Context, stageID, name string) (Revision, error) {
	c, err := s.client(stageID)
	if err != nil {
		return Revision{}, err
	}
	definition, err := s.definition(ctx, c.ecs, stageID, name)
	if err != nil {
		return Revision{}, err
	}
	content, err := json.Marshal(comparableContent(definition))
	if err != nil {
		return Revision{}, err
	}
	return Revision{definition.RegisteredAt, afterSlash(aws.ToString(definition.RegisteredBy)), string(content)}, nil
}

// notCompared are fields that differ in every revision or follow from others.
var notCompared = []string{
	"taskDefinitionArn", "revision", "registeredAt", "registeredBy", "deregisteredAt", "deleteRequestedAt", "status",
	"requiresAttributes", "compatibilities",
}

func comparableContent(definition *types.TaskDefinition) map[string]any {
	content, _ := plain(reflect.ValueOf(definition)).(map[string]any)
	for _, name := range notCompared {
		delete(content, name)
	}
	if containers, ok := content["containerDefinitions"].([]any); ok {
		for _, c := range containers {
			container, _ := c.(map[string]any)
			container["environment"] = byName(container["environment"], "value")
			container["secrets"] = byName(container["secrets"], "valueFrom")
			dropEmpty(container)
		}
		content["containerDefinitions"] = byName(containers, "")
	}
	return content
}

// byName turns a list of things with a name into an object. With field, only
// that one is kept of each. The list stays as it is if a name is missing or
// occurs twice.
func byName(list any, field string) any {
	items, _ := list.([]any)
	result := map[string]any{}
	for _, i := range items {
		item, _ := i.(map[string]any)
		name, ok := item["name"].(string)
		if _, twice := result[name]; !ok || twice {
			return list
		}
		if field != "" {
			value, _ := item[field].(string)
			result[name] = value
			continue
		}
		result[name] = item
	}
	if field == "" {
		for _, item := range result {
			delete(item.(map[string]any), "name")
		}
	}
	return result
}

func dropEmpty(object map[string]any) {
	for name, value := range object {
		if v := reflect.ValueOf(value); value == nil || (v.Kind() == reflect.Map || v.Kind() == reflect.Slice) && v.Len() == 0 {
			delete(object, name)
		}
	}
}

// plain turns the types of the SDK into those of JSON. The fields get the names
// they have in AWS, and what is not set is left out. The keys of maps are chosen
// by the user and stay as they are.
func plain(v reflect.Value) any {
	switch v.Kind() {
	case reflect.Pointer, reflect.Interface:
		if v.IsNil() {
			return nil
		}
		if v.Elem().Kind() == reflect.String {
			return v.Elem().String() // it is set, even if it is empty
		}
		return plain(v.Elem())
	case reflect.Struct:
		if t, ok := v.Interface().(time.Time); ok {
			return t.UTC().Format(time.RFC3339)
		}
		object := map[string]any{}
		for i := range v.NumField() {
			if field := v.Type().Field(i); field.IsExported() {
				object[lowerFirst(field.Name)] = plain(v.Field(i))
			}
		}
		dropEmpty(object)
		return object
	case reflect.Map:
		object := map[string]any{}
		for _, key := range v.MapKeys() {
			object[key.String()] = plain(v.MapIndex(key))
		}
		return object
	case reflect.Slice:
		list := make([]any, v.Len())
		for i := range list {
			list[i] = plain(v.Index(i))
		}
		return list
	case reflect.String:
		if v.String() == "" { // an enum that is not set
			return nil
		}
		return v.String()
	default:
		return v.Interface()
	}
}

func lowerFirst(name string) string {
	first, size := utf8.DecodeRuneInString(name)
	return string(unicode.ToLower(first)) + name[size:]
}
