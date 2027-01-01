package dynamodb

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

// Allow reports whether a table of a stage may be changed. typed is what the user
// has typed to confirm it.
type Allow func(stageID, resource, typed string) error

var (
	errChanged    = errors.New("somebody has changed or deleted the item in the meantime. Nothing was written. Query it again")
	errExists     = errors.New("an item with this key exists already. Nothing was written")
	errUnchanged  = errors.New("the item is the same as before")
	errKeyChanged = errors.New("the key of an item cannot be changed. Create a new item instead")
)

// changing returns the client for a change, if the stage allows it, and the
// attributes that identify an item. As with all changes, typed is what the user has
// typed to confirm it: the name of the table. AWS says what that is, not the caller.
func (s *Service) changing(ctx context.Context, stageID, table, typed string) (dynamoDBAPI, []string, error) {
	c, err := s.client(stageID)
	if err != nil {
		return nil, nil, err
	}
	out, err := c.dynamoDB.DescribeTable(ctx, &dynamodb.DescribeTableInput{TableName: &table})
	if err != nil {
		return nil, nil, err
	}
	if err := s.allow(stageID, aws.ToString(out.Table.TableName), typed); err != nil {
		return nil, nil, err
	}
	var keys []string
	for _, k := range out.Table.KeySchema {
		keys = append(keys, aws.ToString(k.AttributeName))
	}
	return c.dynamoDB, keys, nil
}

// CreateItem writes a new item, given in the JSON of DynamoDB. It fails if there is
// one with the same key.
func (s *Service) CreateItem(ctx context.Context, stageID, table, typed, item string) error {
	client, keys, err := s.changing(ctx, stageID, table, typed)
	if err != nil {
		return err
	}
	content, err := decodeItem(item)
	if err != nil {
		return err
	}
	if _, err := keyOf(content, keys); err != nil {
		return err
	}
	e := newExpression()
	_, err = client.PutItem(ctx, &dynamodb.PutItemInput{
		TableName: &table, Item: content, ConditionExpression: aws.String(fmt.Sprintf("attribute_not_exists(%s)", e.name(keys[0]))), ExpressionAttributeNames: e.usedNames(),
	}, once)
	if isRefused(err) {
		return errExists
	}
	return err
}

// ChangeItem turns an item into another one with the same key, and returns what it
// is like then. All items are in the JSON of DynamoDB. old is what the user has seen.
// It fails if the item is not like that any more. It only writes what differs, so
// that an attribute that somebody has added meanwhile does not get lost.
func (s *Service) ChangeItem(ctx context.Context, stageID, table, typed, old, item string) (string, error) {
	client, keys, err := s.changing(ctx, stageID, table, typed)
	if err != nil {
		return "", err
	}
	before, err := decodeItem(old)
	if err != nil {
		return "", err
	}
	after, err := decodeItem(item)
	if err != nil {
		return "", err
	}
	key, err := keyOf(before, keys)
	if err != nil {
		return "", err
	}
	changed := changedNames(before, after)
	if len(changed) == 0 {
		return "", errUnchanged
	}
	e := newExpression()
	conditions := []string{e.same(before)}
	var set, remove []string
	for _, name := range changed {
		if slices.Contains(keys, name) {
			return "", errKeyChanged
		}
		value, stays := after[name]
		if !stays {
			remove = append(remove, e.name(name))
			continue
		}
		placeholder := e.name(name)
		set = append(set, fmt.Sprintf("%s = %s", placeholder, e.value(value)))
		if _, known := before[name]; !known {
			conditions = append(conditions, fmt.Sprintf("attribute_not_exists(%s)", placeholder))
		}
	}
	var update []string
	if len(set) > 0 {
		update = append(update, "SET "+strings.Join(set, ", "))
	}
	if len(remove) > 0 {
		update = append(update, "REMOVE "+strings.Join(remove, ", "))
	}
	out, err := client.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName: &table, Key: key, UpdateExpression: aws.String(strings.Join(update, " ")), ConditionExpression: aws.String(strings.Join(conditions, " AND ")),
		ExpressionAttributeNames: e.usedNames(), ExpressionAttributeValues: e.usedValues(), ReturnValues: types.ReturnValueAllNew,
	}, once)
	if isRefused(err) {
		return "", errChanged
	}
	if err != nil {
		return "", err
	}
	return encodeItem(out.Attributes)
}

// DeleteItem deletes an item for good. old is what the user has seen, in the JSON
// of DynamoDB. It fails if the item is not like that any more.
func (s *Service) DeleteItem(ctx context.Context, stageID, table, typed, old string) error {
	client, keys, err := s.changing(ctx, stageID, table, typed)
	if err != nil {
		return err
	}
	before, err := decodeItem(old)
	if err != nil {
		return err
	}
	key, err := keyOf(before, keys)
	if err != nil {
		return err
	}
	e := newExpression()
	_, err = client.DeleteItem(ctx, &dynamodb.DeleteItemInput{
		TableName: &table, Key: key, ConditionExpression: aws.String(e.same(before)), ExpressionAttributeNames: e.usedNames(), ExpressionAttributeValues: e.usedValues(),
	}, once)
	if isRefused(err) {
		return errChanged
	}
	return err
}

func keyOf(item map[string]types.AttributeValue, keys []string) (map[string]types.AttributeValue, error) {
	key := map[string]types.AttributeValue{}
	for _, name := range keys {
		value, ok := item[name]
		if !ok {
			return nil, fmt.Errorf("the item has no %s, which is part of its key", name)
		}
		key[name] = value
	}
	return key, nil
}

// same returns the condition that an item still has these values.
func (e *expression) same(item map[string]types.AttributeValue) string {
	var terms []string
	for _, name := range slices.Sorted(maps.Keys(item)) {
		terms = append(terms, e.compare(e.name(name), Equal, item[name], nil))
	}
	return strings.Join(terms, " AND ")
}

func isRefused(err error) bool {
	var refused *types.ConditionalCheckFailedException
	return errors.As(err, &refused)
}

// once stops the SDK from repeating a request whose answer got lost. The user
// decides whether to try again.
func once(o *dynamodb.Options) { o.Retryer = aws.NopRetryer{} }
