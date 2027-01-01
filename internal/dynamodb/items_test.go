package dynamodb

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"

	"github.com/aluedtke7/cloudCommander/internal/uses"
)

func text(s string) types.AttributeValue    { return &types.AttributeValueMemberS{Value: s} }
func numeral(s string) types.AttributeValue { return &types.AttributeValueMemberN{Value: s} }

// next returns two items per page.
func (f *fakeAWS) next(start map[string]types.AttributeValue) (items []map[string]types.AttributeValue, last map[string]types.AttributeValue) {
	first := 0
	if start != nil {
		first, _ = strconv.Atoi(start["at"].(*types.AttributeValueMemberN).Value)
	}
	end := min(first+2, len(f.items))
	if end < len(f.items) {
		last = map[string]types.AttributeValue{"at": numeral(strconv.Itoa(end))}
	}
	return f.items[first:end], last
}

func (f *fakeAWS) Query(_ context.Context, in *dynamodb.QueryInput, _ ...func(*dynamodb.Options)) (*dynamodb.QueryOutput, error) {
	f.queried = append(f.queried, in)
	items, last := f.next(in.ExclusiveStartKey)
	return &dynamodb.QueryOutput{Items: items, ScannedCount: 42, LastEvaluatedKey: last, ConsumedCapacity: &types.ConsumedCapacity{CapacityUnits: aws.Float64(5.5)}}, f.problem("Query", in.TableName)
}

func (f *fakeAWS) Scan(_ context.Context, in *dynamodb.ScanInput, _ ...func(*dynamodb.Options)) (*dynamodb.ScanOutput, error) {
	f.scanned = append(f.scanned, in)
	items, last := f.next(in.ExclusiveStartKey)
	return &dynamodb.ScanOutput{Items: items, ScannedCount: 2, LastEvaluatedKey: last}, f.problem("Scan", in.TableName)
}

func (f *fakeAWS) GetItem(_ context.Context, in *dynamodb.GetItemInput, _ ...func(*dynamodb.Options)) (*dynamodb.GetItemOutput, error) {
	for _, item := range f.items {
		if reflect.DeepEqual(item["id"], in.Key["id"]) {
			return &dynamodb.GetItemOutput{Item: item}, f.problem("GetItem", in.TableName)
		}
	}
	return &dynamodb.GetItemOutput{}, f.problem("GetItem", in.TableName)
}

func (f *fakeAWS) references(_ context.Context, _ string, names uses.Names) ([]uses.Reference, error) {
	return slices.DeleteFunc(slices.Clone(f.found), func(r uses.Reference) bool { return !names.Is(r.Value) }), f.denied["references"]
}

func TestQuery(t *testing.T) {
	s, f := newFixture(t)
	f.items = []map[string]types.AttributeValue{{"id": text("a")}, {"id": text("b")}, {"id": text("c")}}
	query := Query{
		Table: "orders", Index: "by-customer", Descending: true,
		Keys:    []Condition{{Name: "customerId", Type: "S", Operator: Equal, Value: "C-1"}, {Name: "createdAt", Type: "N", Operator: Between, Value: "1", To: "9"}},
		Filters: []Condition{{Name: "status", Operator: Equal, Value: "FAILED"}, {Name: "address.city", Operator: Exists}},
	}
	got, err := s.Items(t.Context(), "dev", query, "")
	if want := (ItemPage{[]string{`{"id":{"S":"a"}}`, `{"id":{"S":"b"}}`}, 42, 5.5, `{"at":{"N":"2"}}`}); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("first page = %+v, %v, want %+v", got, err, want)
	}
	got, err = s.Items(t.Context(), "dev", query, got.Next)
	if err != nil || len(got.Items) != 1 || got.Next != "" {
		t.Errorf("last page = %+v, %v", got, err)
	}
	in := f.queried[1]
	if *in.KeyConditionExpression != "#n3 = :v1 AND #n4 BETWEEN :v2 AND :v3" || *in.FilterExpression != "(#n0 = :v0) AND attribute_exists(#n1.#n2)" || *in.IndexName != "by-customer" || *in.ScanIndexForward || in.Limit != nil {
		t.Errorf("asked for %s with %s, limit %v", *in.KeyConditionExpression, *in.FilterExpression, in.Limit)
	}
	if want := map[string]string{"#n0": "status", "#n1": "address", "#n2": "city", "#n3": "customerId", "#n4": "createdAt"}; !reflect.DeepEqual(in.ExpressionAttributeNames, want) {
		t.Errorf("names = %v", in.ExpressionAttributeNames)
	}
	if want := map[string]types.AttributeValue{":v0": text("FAILED"), ":v1": text("C-1"), ":v2": numeral("1"), ":v3": numeral("9")}; !reflect.DeepEqual(in.ExpressionAttributeValues, want) {
		t.Errorf("values = %v", in.ExpressionAttributeValues)
	}

	for name, keys := range map[string][]Condition{"no key": nil, "not for keys": {{Name: "id", Type: "S", Operator: Contains}}, "no base64": {{Name: "id", Type: "B", Operator: Equal, Value: "?"}}} {
		if _, err := s.Items(t.Context(), "dev", Query{Table: "orders", Keys: keys}, ""); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if len(f.queried) != 2 {
		t.Error("asked AWS although the query makes no sense")
	}
	f.denied["Query"] = errDenied
	if _, err := s.Items(t.Context(), "dev", query, ""); !errors.Is(err, errDenied) {
		t.Errorf("without permission: %v", err)
	}
}

func TestScan(t *testing.T) {
	s, f := newFixture(t)
	if got, err := s.Items(t.Context(), "dev", Query{Table: "orders", Scan: true}, ""); err != nil || got.Items == nil || got.Units != 0 {
		t.Errorf("an empty table: %+v, %v", got, err)
	}
	if in := f.scanned[0]; *in.Limit != plainPage || in.FilterExpression != nil || in.IndexName != nil || in.ExpressionAttributeNames != nil || in.ExpressionAttributeValues != nil {
		t.Errorf("asked for %+v", in)
	}
	f.denied["Scan"] = errDenied
	if _, err := s.Items(t.Context(), "dev", Query{Table: "orders", Scan: true}, ""); !errors.Is(err, errDenied) {
		t.Errorf("without permission: %v", err)
	}
	if _, err := s.Items(t.Context(), "prod", Query{Table: "orders", Scan: true}, ""); err == nil {
		t.Error("no error in a stage that is not signed in")
	}
}

func TestFilters(t *testing.T) {
	for _, test := range []struct {
		condition Condition
		want      string
		values    []types.AttributeValue
	}{
		{Condition{Name: "a", Operator: Equal, Value: "5"}, "(#n0 = :v0 OR #n0 = :v1)", []types.AttributeValue{text("5"), numeral("5")}},
		{Condition{Name: "a", Operator: NotEqual, Value: "true"}, "(#n0 <> :v0 AND #n0 <> :v1)", []types.AttributeValue{text("true"), &types.AttributeValueMemberBOOL{Value: true}}},
		{Condition{Name: "a", Operator: Less, Value: "-1.5e3"}, "(#n0 < :v0 OR #n0 < :v1)", []types.AttributeValue{text("-1.5e3"), numeral("-1.5e3")}},
		{Condition{Name: "a", Operator: Between, Value: "1", To: "x"}, "(#n0 BETWEEN :v0 AND :v1)", []types.AttributeValue{text("1"), text("x")}},
		{Condition{Name: "a", Operator: Between, Value: "9", To: "100"}, "(#n0 BETWEEN :v0 AND :v1)", []types.AttributeValue{numeral("9"), numeral("100")}},
		{Condition{Name: "a", Operator: Equal, Value: "1234e567"}, "(#n0 = :v0)", []types.AttributeValue{text("1234e567")}},
		{Condition{Name: "a", Operator: BeginsWith, Value: "20"}, "(begins_with(#n0, :v0))", []types.AttributeValue{text("20")}},
		{Condition{Name: "a", Operator: Contains, Value: "7"}, "(contains(#n0, :v0) OR contains(#n0, :v1))", []types.AttributeValue{text("7"), numeral("7")}},
		{Condition{Name: "a", Operator: NotExists}, "attribute_not_exists(#n0)", nil},
	} {
		e := newExpression()
		got, err := e.filter([]Condition{test.condition})
		if err != nil || *got != test.want || len(e.values) != len(test.values) {
			t.Errorf("%+v = %v, %v, want %s", test.condition, aws.ToString(got), err, test.want)
			continue
		}
		for i, want := range test.values {
			if value := e.values[":v"+strconv.Itoa(i)]; !reflect.DeepEqual(value, want) {
				t.Errorf("%+v: value %d = %+v, want %+v", test.condition, i, value, want)
			}
		}
	}
	for _, c := range []Condition{{Operator: Exists}, {Name: "a..b", Operator: Exists}, {Name: "a", Operator: "?"}, {Name: "a", Operator: Between, Value: "10", To: "9"}, {Name: "a", Operator: Between, Value: "b", To: "a"}} {
		if _, err := newExpression().filter([]Condition{c}); err == nil {
			t.Errorf("%+v: no error", c)
		}
	}
}

func TestIsNumber(t *testing.T) {
	digits := strings.Repeat("7", 38)
	for text, want := range map[string]bool{
		"0": true, "-1.50": true, ".5": true, "5.": true, "+1e3": true, digits: true, digits + "00": true, "0.000" + digits: true, "9e125": true, "1e-130": true, "0e999": true,
		"": false, ".": false, "-": false, "e5": false, "1.2.3": false, "0x10": false, digits + "7": false, "1e126": false, "10e125": false, "1e-131": false, "1e99999999999999999999": false,
	} {
		if got := isNumber(text); got != want {
			t.Errorf("isNumber(%q) = %v", text, got)
		}
	}
}

func TestValues(t *testing.T) {
	item := map[string]types.AttributeValue{
		"n": numeral("12345678901234567890.10"), "b": &types.AttributeValueMemberB{Value: []byte("hi")}, "yes": &types.AttributeValueMemberBOOL{Value: true}, "nothing": &types.AttributeValueMemberNULL{Value: true},
		"ss": &types.AttributeValueMemberSS{Value: []string{"a"}}, "ns": &types.AttributeValueMemberNS{Value: []string{"1"}}, "bs": &types.AttributeValueMemberBS{Value: [][]byte{[]byte("hi")}},
		"l": &types.AttributeValueMemberL{Value: []types.AttributeValue{text("x"), &types.AttributeValueMemberM{Value: map[string]types.AttributeValue{"k": numeral("1")}}}},
	}
	want := `{"b":{"B":"aGk="},"bs":{"BS":["aGk="]},"l":{"L":[{"S":"x"},{"M":{"k":{"N":"1"}}}]},"n":{"N":"12345678901234567890.10"},"nothing":{"NULL":true},"ns":{"NS":["1"]},"ss":{"SS":["a"]},"yes":{"BOOL":true}}`
	if got, err := encodeItem(item); err != nil || got != want {
		t.Errorf("encodeItem = %s, %v, want %s", got, err, want)
	}
	if got, err := decodeItem(want); err != nil || !reflect.DeepEqual(got, item) {
		t.Errorf("decodeItem = %v, %v", got, err)
	}
	key := map[string]types.AttributeValue{"s": text(""), "n": numeral("1.0"), "b": &types.AttributeValueMemberB{Value: []byte("hi")}}
	encoded, err := encodeItem(key)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := decodeItem(encoded); err != nil || !reflect.DeepEqual(got, key) {
		t.Errorf("decodeItem = %v, %v", got, err)
	}
	for _, text := range []string{"no JSON", `null`, `{} {}`, `{"a":1}`, `{"a":{"S":"1","N":"1"}}`, `{"a":{"S":null}}`, `{"a":{"X":"1"}}`, `{"a":{"N":"x"}}`, `{"a":{"N":".5"}}`, `{"a":{"N":"+5"}}`, `{"a":{"N":"007"}}`, `{"a":{"NS":["x"]}}`, `{"a":{"L":["x"]}}`, `{"a":{"M":{"b":{"S":1}}}}`} {
		if _, err := decodeItem(text); err == nil {
			t.Errorf("%s: no error", text)
		}
	}
}

func TestItem(t *testing.T) {
	s, f := newFixture(t)
	f.items = []map[string]types.AttributeValue{{"id": text("a"), "total": numeral("1.50")}}
	if got, err := s.Item(t.Context(), "dev", "orders", `{"id":{"S":"a"}}`); err != nil || got != `{"id":{"S":"a"},"total":{"N":"1.50"}}` {
		t.Errorf("Item = %s, %v", got, err)
	}
	if _, err := s.Item(t.Context(), "dev", "orders", `{"id":{"S":"b"}}`); !errors.Is(err, errNoItem) {
		t.Errorf("an item that is gone: %v", err)
	}
	f.denied["GetItem"] = errDenied
	if _, err := s.Item(t.Context(), "dev", "orders", `{"id":{"S":"a"}}`); !errors.Is(err, errDenied) {
		t.Errorf("without permission: %v", err)
	}
}

func TestRecentQueries(t *testing.T) {
	s, _ := newFixture(t)
	if got := s.RecentQueries("dev", "orders"); got == nil || len(got) != 0 {
		t.Errorf("at first: %v", got)
	}
	query := func(value string) Query {
		return Query{Table: "orders", Keys: []Condition{{Name: "id", Type: "S", Operator: Equal, Value: value}}}
	}
	for _, value := range []string{"1", "2", "3", "4", "5", "6", "4"} {
		if _, err := s.RememberQuery("dev", query(value)); err != nil {
			t.Fatal(err)
		}
	}
	var values []string
	for _, q := range s.RecentQueries("dev", "orders") {
		values = append(values, q.Keys[0].Value)
	}
	if !slices.Equal(values, []string{"4", "6", "5", "3", "2"}) || len(s.RecentQueries("prod", "orders"))+len(s.RecentQueries("dev", "carts")) != 0 {
		t.Errorf("recent = %v", values)
	}
}

func TestUses(t *testing.T) {
	s, f := newFixture(t)
	f.tables = []*types.TableDescription{named("orders"), named("orders-archive")}
	reference := func(name, value string, atStart bool) uses.Reference {
		return uses.Reference{Kind: uses.Function, ARN: name, Name: name, Variable: "TABLE", Value: value, AtStart: atStart}
	}
	f.found = []uses.Reference{
		reference("by-name", "orders", false), reference("by-arn", arns+"orders", false), reference("by-stream", arns+"orders/stream/1", false), reference("parameter", "orders", true),
		reference("other", "orders-archive", false), reference("other-arn", arns+"orders-archive", false), reference("secret", "hunter2", false),
	}
	names := func() (found []string) {
		got, err := s.Uses(t.Context(), "dev", "orders", arns+"orders", true)
		if err != nil {
			t.Fatal(err)
		}
		for _, use := range got.Uses {
			found = append(found, use.Name)
		}
		return append(found, got.Error)
	}
	if got := names(); !slices.Equal(got, []string{"by-arn", "by-name", "by-stream", ""}) {
		t.Errorf("uses = %v", got)
	}
	f.denied["ListTables"] = errDenied
	if got := names(); !slices.Equal(got, []string{"by-arn", "by-stream", "denied"}) {
		t.Errorf("without the names = %v", got)
	}
}
