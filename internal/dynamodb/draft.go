package dynamodb

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

// Draft is an item as the user has written it, and how it differs from the old one.
type Draft struct {
	// Item is in the JSON of DynamoDB.
	Item    string   `json:"item"`
	Changes []Change `json:"changes"`
}

// Change is an attribute that gets another value. Values are in the JSON of
// DynamoDB, and empty if there is none.
type Change struct {
	Name   string `json:"name"`
	Before string `json:"before"`
	After  string `json:"after"`
}

// ReadDraft reads an item that the user has written. With typed, the text is in the
// JSON of DynamoDB. Otherwise it is usual JSON, and values keep the types they have
// in known: the old item, or what the user has written with types before. Both are
// in the JSON of DynamoDB. It does not ask AWS. The frontend cannot do this on its
// own, because JavaScript rounds numbers.
func (s *Service) ReadDraft(text string, typed bool, old, known string) (Draft, error) {
	before, err := decodeItem(old)
	if err != nil {
		return Draft{}, err
	}
	withTypes, err := decodeItem(known)
	if err != nil {
		return Draft{}, err
	}
	read := func() (map[string]types.AttributeValue, error) { return inferItem(text, withTypes) }
	if typed {
		read = func() (map[string]types.AttributeValue, error) { return decodeItem(text) }
	}
	after, err := read()
	if err != nil {
		return Draft{}, err
	}
	draft := Draft{Changes: []Change{}}
	if draft.Item, err = encodeItem(after); err != nil {
		return Draft{}, err
	}
	for _, name := range changedNames(before, after) {
		change := Change{Name: name}
		if change.Before, err = encodeAttribute(before, name); err != nil {
			return Draft{}, err
		}
		if change.After, err = encodeAttribute(after, name); err != nil {
			return Draft{}, err
		}
		draft.Changes = append(draft.Changes, change)
	}
	return draft, nil
}

// changedNames returns the attributes that differ in two items.
func changedNames(before, after map[string]types.AttributeValue) []string {
	all := maps.Clone(before)
	maps.Copy(all, after)
	return slices.DeleteFunc(slices.Sorted(maps.Keys(all)), func(name string) bool { return reflect.DeepEqual(before[name], after[name]) })
}

func encodeAttribute(item map[string]types.AttributeValue, name string) (string, error) {
	value, ok := item[name]
	if !ok {
		return "", nil
	}
	typed, err := typedValue(value)
	if err != nil {
		return "", err
	}
	text, err := json.Marshal(typed)
	return string(text), err
}

var errNoObject = errors.New("an item is a JSON object, such as {\"id\": \"1\"}")

// decodeJSON reads a single JSON value. Numbers stay as they are written.
func decodeJSON(text string, v any) error {
	decoder := json.NewDecoder(strings.NewReader(text))
	decoder.UseNumber()
	if err := decoder.Decode(v); err != nil {
		return err
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return errors.New("there is more text after the JSON")
	}
	return nil
}

// inferItem reads usual JSON, which has no sets and no bytes. Those keep their type
// if the old item has one under the same name.
func inferItem(text string, old map[string]types.AttributeValue) (map[string]types.AttributeValue, error) {
	var content any
	if err := decodeJSON(text, &content); err != nil {
		return nil, err
	}
	fields, ok := content.(map[string]any)
	if !ok {
		return nil, errNoObject
	}
	return inferFields(fields, old)
}

func inferFields(fields map[string]any, old map[string]types.AttributeValue) (map[string]types.AttributeValue, error) {
	item := map[string]types.AttributeValue{}
	for _, name := range slices.Sorted(maps.Keys(fields)) {
		value, err := inferValue(fields[name], old[name])
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		item[name] = value
	}
	return item, nil
}

func inferValue(value any, old types.AttributeValue) (types.AttributeValue, error) {
	switch v := value.(type) {
	case string:
		if _, ok := old.(*types.AttributeValueMemberB); ok {
			return keyValue(string(types.ScalarAttributeTypeB), v)
		}
		return &types.AttributeValueMemberS{Value: v}, nil
	case json.Number:
		return numberValue(v.String())
	case bool:
		return &types.AttributeValueMemberBOOL{Value: v}, nil
	case nil:
		return &types.AttributeValueMemberNULL{Value: true}, nil
	case map[string]any:
		var fields map[string]types.AttributeValue
		if m, ok := old.(*types.AttributeValueMemberM); ok {
			fields = m.Value
		}
		inner, err := inferFields(v, fields)
		return &types.AttributeValueMemberM{Value: inner}, err
	case []any:
		return inferList(v, old)
	default:
		return nil, fmt.Errorf("unknown value %v", value)
	}
}

var errNeedsTypes = errors.New("this list has sets or bytes in it, which usual JSON cannot tell from other values. Edit it with types")

func inferList(list []any, old types.AttributeValue) (types.AttributeValue, error) {
	switch o := old.(type) {
	case *types.AttributeValueMemberSS, *types.AttributeValueMemberNS, *types.AttributeValueMemberBS:
		if set, ok := inferSet(list, o); ok {
			return set, nil
		}
		return nil, errors.New("a set needs at least one value, and all of the same type. Remove the attribute, or edit it with types")
	case *types.AttributeValueMemberL:
		if slices.ContainsFunc(o.Value, needsTypes) {
			// Nobody knows which of the old values a new one stands for.
			if !reflect.DeepEqual(plainValue(o), any(list)) {
				return nil, errNeedsTypes
			}
			return o, nil
		}
	}
	values := make([]types.AttributeValue, len(list))
	for i, v := range list {
		var err error
		if values[i], err = inferValue(v, nil); err != nil {
			return nil, err
		}
	}
	return &types.AttributeValueMemberL{Value: values}, nil
}

// inferSet returns a set of the same type as old, if the values fit.
func inferSet(list []any, old types.AttributeValue) (types.AttributeValue, bool) {
	var texts []string
	var bytes [][]byte
	_, numbers := old.(*types.AttributeValueMemberNS)
	_, binary := old.(*types.AttributeValueMemberBS)
	for _, value := range list {
		number, isNumberValue := value.(json.Number)
		text, isText := value.(string)
		switch {
		case numbers && isNumberValue && isNumber(number.String()):
			texts = append(texts, number.String())
		case binary && isText:
			b, err := base64.StdEncoding.DecodeString(text)
			if err != nil {
				return nil, false
			}
			bytes = append(bytes, b)
		case !numbers && !binary && isText:
			texts = append(texts, text)
		default:
			return nil, false
		}
	}
	switch {
	case len(list) == 0:
		return nil, false
	case numbers:
		return &types.AttributeValueMemberNS{Value: texts}, true
	case binary:
		return &types.AttributeValueMemberBS{Value: bytes}, true
	default:
		return &types.AttributeValueMemberSS{Value: texts}, true
	}
}

// needsTypes reports whether usual JSON does not tell the type of a value, or of
// one inside of it.
func needsTypes(value types.AttributeValue) bool {
	switch v := value.(type) {
	case *types.AttributeValueMemberB, *types.AttributeValueMemberSS, *types.AttributeValueMemberNS, *types.AttributeValueMemberBS:
		return true
	case *types.AttributeValueMemberL:
		return slices.ContainsFunc(v.Value, needsTypes)
	case *types.AttributeValueMemberM:
		return slices.ContainsFunc(slices.Collect(maps.Values(v.Value)), needsTypes)
	default:
		return false
	}
}

// plainValue returns a value as decodeJSON would read it from usual JSON.
func plainValue(value types.AttributeValue) any {
	list := func(count int, at func(i int) any) any {
		all := make([]any, count)
		for i := range all {
			all[i] = at(i)
		}
		return all
	}
	switch v := value.(type) {
	case *types.AttributeValueMemberS:
		return v.Value
	case *types.AttributeValueMemberN:
		return json.Number(v.Value)
	case *types.AttributeValueMemberBOOL:
		return v.Value
	case *types.AttributeValueMemberB:
		return base64.StdEncoding.EncodeToString(v.Value)
	case *types.AttributeValueMemberSS:
		return list(len(v.Value), func(i int) any { return v.Value[i] })
	case *types.AttributeValueMemberNS:
		return list(len(v.Value), func(i int) any { return json.Number(v.Value[i]) })
	case *types.AttributeValueMemberBS:
		return list(len(v.Value), func(i int) any { return base64.StdEncoding.EncodeToString(v.Value[i]) })
	case *types.AttributeValueMemberL:
		return list(len(v.Value), func(i int) any { return plainValue(v.Value[i]) })
	case *types.AttributeValueMemberM:
		fields := map[string]any{}
		for name, inner := range v.Value {
			fields[name] = plainValue(inner)
		}
		return fields
	default:
		return nil
	}
}
