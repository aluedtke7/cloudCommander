package dynamodb

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"maps"
	"slices"

	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

// Items go to the frontend in the JSON of DynamoDB, where every value comes with
// its type, such as {"total":{"N":"129.90"}}. Numbers are text there, so none gets
// rounded.

// encodeItem writes an item as JSON.
func encodeItem(item map[string]types.AttributeValue) (string, error) {
	typed := map[string]any{}
	for name, value := range item {
		v, err := typedValue(value)
		if err != nil {
			return "", fmt.Errorf("%s: %w", name, err)
		}
		typed[name] = v
	}
	text, err := json.Marshal(typed)
	return string(text), err
}

func typedValue(value types.AttributeValue) (map[string]any, error) {
	switch v := value.(type) {
	case *types.AttributeValueMemberS:
		return map[string]any{"S": v.Value}, nil
	case *types.AttributeValueMemberN:
		return map[string]any{"N": v.Value}, nil
	case *types.AttributeValueMemberBOOL:
		return map[string]any{"BOOL": v.Value}, nil
	case *types.AttributeValueMemberNULL:
		return map[string]any{"NULL": v.Value}, nil
	case *types.AttributeValueMemberB:
		return map[string]any{"B": v.Value}, nil // as base64
	case *types.AttributeValueMemberSS:
		return map[string]any{"SS": v.Value}, nil
	case *types.AttributeValueMemberNS:
		return map[string]any{"NS": v.Value}, nil
	case *types.AttributeValueMemberBS:
		return map[string]any{"BS": v.Value}, nil
	case *types.AttributeValueMemberL:
		list := make([]any, len(v.Value))
		for i, inner := range v.Value {
			typed, err := typedValue(inner)
			if err != nil {
				return nil, err
			}
			list[i] = typed
		}
		return map[string]any{"L": list}, nil
	case *types.AttributeValueMemberM:
		fields := map[string]any{}
		for name, inner := range v.Value {
			typed, err := typedValue(inner)
			if err != nil {
				return nil, err
			}
			fields[name] = typed
		}
		return map[string]any{"M": fields}, nil
	default:
		return nil, fmt.Errorf("DynamoDB: unknown type %T", value)
	}
}

// decodeItem reads an item, or the key of one, from the same JSON.
func decodeItem(text string) (map[string]types.AttributeValue, error) {
	var fields map[string]json.RawMessage
	if err := decodeJSON(text, &fields); err != nil {
		return nil, err
	}
	if fields == nil {
		return nil, errNoObject
	}
	return decodeFields(fields)
}

func decodeFields(fields map[string]json.RawMessage) (map[string]types.AttributeValue, error) {
	item := map[string]types.AttributeValue{}
	for _, name := range slices.Sorted(maps.Keys(fields)) {
		value, err := decodeValue(fields[name])
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		item[name] = value
	}
	return item, nil
}

func decodeValue(text json.RawMessage) (types.AttributeValue, error) {
	var typed map[string]json.RawMessage
	if err := json.Unmarshal(text, &typed); err != nil || len(typed) != 1 {
		return nil, fmt.Errorf(`%s has no type, such as {"S": "text"}`, text)
	}
	for kind, content := range typed {
		if string(content) == "null" {
			break // json.Unmarshal would take it for an empty value
		}
		switch kind {
		case "S":
			return decoded(content, func(v string) (types.AttributeValue, error) { return &types.AttributeValueMemberS{Value: v}, nil })
		case "N":
			return decoded(content, numberValue)
		case "B":
			return decoded(content, func(v []byte) (types.AttributeValue, error) { return &types.AttributeValueMemberB{Value: v}, nil })
		case "BOOL":
			return decoded(content, func(v bool) (types.AttributeValue, error) { return &types.AttributeValueMemberBOOL{Value: v}, nil })
		case "NULL":
			return decoded(content, func(v bool) (types.AttributeValue, error) { return &types.AttributeValueMemberNULL{Value: v}, nil })
		case "SS":
			return decoded(content, func(v []string) (types.AttributeValue, error) { return &types.AttributeValueMemberSS{Value: v}, nil })
		case "NS":
			return decoded(content, func(v []string) (types.AttributeValue, error) {
				for _, text := range v {
					if _, err := numberValue(text); err != nil {
						return nil, err
					}
				}
				return &types.AttributeValueMemberNS{Value: v}, nil
			})
		case "BS":
			return decoded(content, func(v [][]byte) (types.AttributeValue, error) { return &types.AttributeValueMemberBS{Value: v}, nil })
		case "L":
			return decoded(content, func(v []json.RawMessage) (types.AttributeValue, error) {
				list := make([]types.AttributeValue, len(v))
				for i, inner := range v {
					var err error
					if list[i], err = decodeValue(inner); err != nil {
						return nil, err
					}
				}
				return &types.AttributeValueMemberL{Value: list}, nil
			})
		case "M":
			return decoded(content, func(v map[string]json.RawMessage) (types.AttributeValue, error) {
				fields, err := decodeFields(v)
				return &types.AttributeValueMemberM{Value: fields}, err
			})
		}
	}
	return nil, fmt.Errorf("%s has no type that DynamoDB knows", text)
}

// decoded reads the content of a value and hands it over.
func decoded[T any](content json.RawMessage, use func(T) (types.AttributeValue, error)) (types.AttributeValue, error) {
	var v T
	if err := json.Unmarshal(content, &v); err != nil {
		return nil, err
	}
	return use(v)
}

// numberValue only takes numbers that can be written in usual JSON as well, unlike
// .5 or 007.
func numberValue(text string) (types.AttributeValue, error) {
	if !isNumber(text) || !json.Valid([]byte(text)) {
		return nil, fmt.Errorf("DynamoDB cannot hold the number %q", text)
	}
	return &types.AttributeValueMemberN{Value: text}, nil
}

// keyValue turns what the user has typed into a value of a type. Bytes are base64.
func keyValue(kind, text string) (types.AttributeValue, error) {
	switch kind {
	case string(types.ScalarAttributeTypeN):
		return &types.AttributeValueMemberN{Value: text}, nil
	case string(types.ScalarAttributeTypeB):
		bytes, err := base64.StdEncoding.DecodeString(text)
		if err != nil {
			return nil, fmt.Errorf("DynamoDB: %q is no base64", text)
		}
		return &types.AttributeValueMemberB{Value: bytes}, nil
	default:
		return &types.AttributeValueMemberS{Value: text}, nil
	}
}
