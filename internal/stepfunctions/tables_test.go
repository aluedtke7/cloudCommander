package stepfunctions

import (
	"reflect"
	"testing"

	"github.com/aluedtke7/cloudCommander/internal/uses"
)

func TestTablesIn(t *testing.T) {
	definition := `{"StartAt":"A","States":{
		"Read":{"Type":"Task","Resource":"arn:aws:states:::dynamodb:getItem","Parameters":{"TableName":"orders","Key":{"id":{"S.$":"$.id"}}}},
		"Later":{"Type":"Task","Resource":"arn:aws:states:::dynamodb:getItem","Parameters":{"TableName.$":"$.table"}},
		"Batch":{"Type":"Task","Resource":"arn:aws:states:::aws-sdk:dynamodb:batchGetItem","Arguments":{"RequestItems":{"carts":{},"stock":{}}}},
		"Each":{"Type":"Map","ItemProcessor":{"States":{"Write":{"Type":"Task","Resource":"arn:aws:states:::aws-sdk:dynamodb:transactWriteItems","Parameters":{"TransactItems":[{"Put":{"TableName":"orders"}},{"Delete":{"TableName":"carts"}}]}}}}},
		"Call":{"Type":"Task","Resource":"arn:aws:states:::lambda:invoke","Parameters":{"Payload":{"TableName":"not this one"}}}
	}}`
	want := []tableUse{{"Batch", "carts"}, {"Batch", "stock"}, {"Write", "orders"}, {"Write", "carts"}, {"Read", "orders"}}
	if got := tablesIn(definition); !reflect.DeepEqual(got, want) {
		t.Errorf("tablesIn = %v, want %v", got, want)
	}
	if got := tablesIn("no JSON"); got != nil {
		t.Errorf("no JSON: %v", got)
	}
}

func TestTableReferences(t *testing.T) {
	f := newFixture(t)
	read := func(table string) string {
		return `{"StartAt":"Read","States":{"Read":{"Type":"Task","Resource":"arn:aws:states:::dynamodb:getItem","Parameters":{"TableName":"` + table + `"},"End":true}}}`
	}
	f.aws.definitions["a"], f.aws.definitions["z"] = read("orders"), read("orders")
	names := uses.Names{Is: func(value string) bool { return value == "orders" }}
	want := []uses.Reference{
		{Kind: uses.StateMachine, ARN: "a", Name: "Apple", Variable: "Read", Value: "orders"}, {Kind: uses.StateMachine, ARN: "z", Name: "zebra", Variable: "Read", Value: "orders"},
	}
	if got, err := f.TableReferences(t.Context(), "dev", names); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("TableReferences = %+v, %v, want %+v", got, err, want)
	}
	delete(f.aws.definitions, "z")
	delete(f.flows, "z")
	if got, err := f.TableReferences(t.Context(), "dev", names); err == nil || len(got) != 1 {
		t.Errorf("TableReferences = %+v, %v next to an unreadable state machine", got, err)
	}
}

func TestTableReferencesLeavesOutOtherNames(t *testing.T) {
	f := newFixture(t)
	f.aws.definitions["a"] = `{"StartAt":"Read","States":{"Read":{"Type":"Task","Resource":"arn:aws:states:::dynamodb:getItem","Parameters":{"TableName":"carts"},"End":true}}}`
	f.aws.definitions["z"] = f.aws.definitions["a"]
	if got, err := f.TableReferences(t.Context(), "dev", uses.Names{Is: func(value string) bool { return value == "orders" }}); err != nil || got != nil {
		t.Errorf("TableReferences = %+v, %v", got, err)
	}
}
