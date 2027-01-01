package dynamodb

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

var errForbidden = errors.New("forbidden")

func allow(stageID, resource, typed string) error {
	if stageID != "dev" || typed != resource {
		return errForbidden
	}
	return nil
}

func (f *fakeAWS) tries(options []func(*dynamodb.Options)) {
	var o dynamodb.Options
	for _, option := range options {
		option(&o)
	}
	if o.Retryer != nil {
		f.retries = o.Retryer.MaxAttempts()
	}
}

func (f *fakeAWS) PutItem(_ context.Context, in *dynamodb.PutItemInput, options ...func(*dynamodb.Options)) (*dynamodb.PutItemOutput, error) {
	f.put = append(f.put, in)
	f.tries(options)
	return &dynamodb.PutItemOutput{}, f.problem("PutItem", in.TableName)
}

func (f *fakeAWS) UpdateItem(_ context.Context, in *dynamodb.UpdateItemInput, options ...func(*dynamodb.Options)) (*dynamodb.UpdateItemOutput, error) {
	f.updated = append(f.updated, in)
	f.tries(options)
	return &dynamodb.UpdateItemOutput{Attributes: map[string]types.AttributeValue{"id": text("1"), "by": text("AWS")}}, f.problem("UpdateItem", in.TableName)
}

func (f *fakeAWS) DeleteItem(_ context.Context, in *dynamodb.DeleteItemInput, options ...func(*dynamodb.Options)) (*dynamodb.DeleteItemOutput, error) {
	f.deleted = append(f.deleted, in)
	f.tries(options)
	return &dynamodb.DeleteItemOutput{}, f.problem("DeleteItem", in.TableName)
}

func changeable(t *testing.T) (*Service, *fakeAWS) {
	s, f := newFixture(t)
	table := named("orders")
	table.KeySchema = []types.KeySchemaElement{hash("id")}
	f.tables = []*types.TableDescription{table}
	return s, f
}

const oldItem = `{"id":{"S":"1"},"status":{"S":"FAILED"},"note":{"S":"x"}}`

func TestCreateItem(t *testing.T) {
	s, f := changeable(t)
	if err := s.CreateItem(t.Context(), "dev", "orders", "orders", oldItem); err != nil {
		t.Fatal(err)
	}
	if in := f.put[0]; *in.ConditionExpression != "attribute_not_exists(#n0)" || in.ExpressionAttributeNames["#n0"] != "id" || len(in.Item) != 3 || f.retries != 1 {
		t.Errorf("put %+v, %d tries", in, f.retries)
	}
	if err := s.CreateItem(t.Context(), "dev", "orders", "orders", `{"status":{"S":"OPEN"}}`); err == nil || len(f.put) != 1 {
		t.Errorf("without a key: %v", err)
	}
	f.denied["PutItem"] = &types.ConditionalCheckFailedException{}
	if err := s.CreateItem(t.Context(), "dev", "orders", "orders", oldItem); !errors.Is(err, errExists) {
		t.Errorf("an item that exists: %v", err)
	}
}

func TestChangeItem(t *testing.T) {
	s, f := changeable(t)
	got, err := s.ChangeItem(t.Context(), "dev", "orders", "orders", oldItem, `{"id":{"S":"1"},"status":{"S":"OPEN"},"count":{"N":"0"}}`)
	if err != nil || got != `{"by":{"S":"AWS"},"id":{"S":"1"}}` {
		t.Fatalf("ChangeItem = %s, %v", got, err)
	}
	in := f.updated[0]
	if want := "#n0 = :v0 AND #n1 = :v1 AND #n2 = :v2 AND attribute_not_exists(#n3)"; *in.ConditionExpression != want {
		t.Errorf("condition %s, want %s", *in.ConditionExpression, want)
	}
	if want := "SET #n3 = :v3, #n5 = :v4 REMOVE #n4"; *in.UpdateExpression != want {
		t.Errorf("update %s, want %s", *in.UpdateExpression, want)
	}
	if want := map[string]string{"#n0": "id", "#n1": "note", "#n2": "status", "#n3": "count", "#n4": "note", "#n5": "status"}; !reflect.DeepEqual(in.ExpressionAttributeNames, want) {
		t.Errorf("names %v", in.ExpressionAttributeNames)
	}
	if want := map[string]types.AttributeValue{":v0": text("1"), ":v1": text("x"), ":v2": text("FAILED"), ":v3": numeral("0"), ":v4": text("OPEN")}; !reflect.DeepEqual(in.ExpressionAttributeValues, want) {
		t.Errorf("values %v", in.ExpressionAttributeValues)
	}
	if want := map[string]types.AttributeValue{"id": text("1")}; !reflect.DeepEqual(in.Key, want) || in.ReturnValues != types.ReturnValueAllNew || f.retries != 1 {
		t.Errorf("key %v, returns %s, %d tries", in.Key, in.ReturnValues, f.retries)
	}
	for want, item := range map[error]string{errUnchanged: oldItem, errKeyChanged: strings.Replace(oldItem, `"1"`, `"2"`, 1)} {
		if _, err := s.ChangeItem(t.Context(), "dev", "orders", "orders", oldItem, item); !errors.Is(err, want) || len(f.updated) != 1 {
			t.Errorf("error %v, want %v", err, want)
		}
	}
	f.denied["UpdateItem"] = &types.ConditionalCheckFailedException{}
	if _, err := s.ChangeItem(t.Context(), "dev", "orders", "orders", oldItem, `{"id":{"S":"1"}}`); !errors.Is(err, errChanged) {
		t.Errorf("an item that has changed: %v", err)
	}
}

func TestDeleteItem(t *testing.T) {
	s, f := changeable(t)
	if err := s.DeleteItem(t.Context(), "dev", "orders", "orders", oldItem); err != nil {
		t.Fatal(err)
	}
	if in := f.deleted[0]; *in.ConditionExpression != "#n0 = :v0 AND #n1 = :v1 AND #n2 = :v2" || len(in.Key) != 1 || f.retries != 1 {
		t.Errorf("deleted %+v, %d tries", in, f.retries)
	}
	f.denied["DeleteItem"] = &types.ConditionalCheckFailedException{}
	if err := s.DeleteItem(t.Context(), "dev", "orders", "orders", oldItem); !errors.Is(err, errChanged) {
		t.Errorf("an item that has changed: %v", err)
	}
}

func TestChangesNeedConfirmation(t *testing.T) {
	s, f := changeable(t)
	_, changeErr := s.ChangeItem(t.Context(), "dev", "orders", "order", oldItem, `{"id":{"S":"1"}}`)
	for _, err := range []error{changeErr, s.CreateItem(t.Context(), "dev", "orders", "", oldItem), s.DeleteItem(t.Context(), "dev", "orders", "1", oldItem)} {
		if !errors.Is(err, errForbidden) {
			t.Errorf("error %v", err)
		}
	}
	if len(f.put)+len(f.updated)+len(f.deleted) != 0 {
		t.Error("changed something without confirmation")
	}
	// The name that counts is that of AWS, not what the caller asks for.
	f.tables[0].TableName = aws.String("orders")
	if err := s.DeleteItem(t.Context(), "dev", "gone", "gone", oldItem); err == nil {
		t.Error("no error for a table that does not exist")
	}
}

func TestReadDraft(t *testing.T) {
	s, _ := newFixture(t)
	old := `{"b":{"B":"aGk="},"id":{"S":"1"},"m":{"M":{"tags":{"SS":["x"]}}},"mixed":{"L":[{"NS":["1"]},{"S":"a"}]},"n":{"N":"1"}}`
	plain := `{"b":"aGk=","id":"1","m":{"tags":["x"]},"mixed":[[1],"a"],"n":1}`
	if got, err := s.ReadDraft(plain, false, old, old); err != nil || got.Item != old || len(got.Changes) != 0 {
		t.Errorf("unchanged = %+v, %v", got, err)
	}
	got, err := s.ReadDraft(`{"b":"aG8=","id":"1","m":{"tags":["y","z"],"list":["y"]},"mixed":[[1],"a"],"big":12345678901234567890.10,"none":null}`, false, old, old)
	want := []Change{
		{"b", `{"B":"aGk="}`, `{"B":"aG8="}`}, {"big", "", `{"N":"12345678901234567890.10"}`},
		{"m", `{"M":{"tags":{"SS":["x"]}}}`, `{"M":{"list":{"L":[{"S":"y"}]},"tags":{"SS":["y","z"]}}}`}, {"n", `{"N":"1"}`, ""}, {"none", "", `{"NULL":true}`},
	}
	if err != nil || !reflect.DeepEqual(got.Changes, want) {
		t.Errorf("changes = %+v, %v, want %+v", got.Changes, err, want)
	}
	if got, err := s.ReadDraft(`{"id":{"SS":["1"]}}`, true, `{"id":{"S":"1"}}`, `{"id":{"S":"1"}}`); err != nil || got.Item != `{"id":{"SS":["1"]}}` || len(got.Changes) != 1 {
		t.Errorf("with types = %+v, %v", got, err)
	}
	// The user has added a set with types, and goes on without them.
	got, err = s.ReadDraft(`{"id":"1","tags":["a","b"]}`, false, `{"id":{"S":"1"}}`, `{"id":{"S":"1"},"tags":{"SS":["a"]}}`)
	if want := []Change{{"tags", "", `{"SS":["a","b"]}`}}; err != nil || !reflect.DeepEqual(got.Changes, want) {
		t.Errorf("after an edit with types = %+v, %v", got, err)
	}
	for _, text := range []string{"", "[]", "null", `{"id":"1"} x`, `{"id":1e999}`, `{"b":"?"}`, `{"m":{"tags":[]}}`, `{"m":{"tags":["x",1]}}`, `{"mixed":["a",[1]]}`} {
		if got, err := s.ReadDraft(text, false, old, old); err == nil {
			t.Errorf("%s: no error but %+v", text, got)
		}
	}
}
