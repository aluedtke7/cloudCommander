package sns

import (
	"reflect"
	"testing"
)

func number(name, value string) Attribute { return Attribute{name, TypeNumber, value} }
func text(name, value string) Attribute   { return Attribute{name, TypeString, value} }
func array(name, value string) Attribute  { return Attribute{name, TypeArray, value} }

func inAttributes(policy string, attributes ...Attribute) Recipient {
	return recipient(SubscriptionDetails{FilterPolicy: policy, FilterScope: ScopeAttributes}, Draft{Body: "text", Attributes: attributes})
}

func inBody(policy, body string) Recipient {
	return recipient(SubscriptionDetails{FilterPolicy: policy, FilterScope: ScopeBody}, Draft{Body: body})
}

// The cases are the examples in the documentation of SNS.
func TestDocumentedOperators(t *testing.T) {
	for _, test := range []struct {
		conditions string
		value      string // JSON
		want       Answer
	}{
		{`["rugby","tennis"]`, `"rugby"`, Yes},
		{`["rugby","tennis"]`, `"Rugby"`, No},
		{`["rugby","tennis"]`, `["soccer","rugby"]`, Yes},
		{`["rugby","tennis"]`, `["soccer"]`, No},
		{`["rugby","tennis"]`, `[]`, No},
		{`[{"anything-but":["rugby","tennis"]}]`, `"baseball"`, Yes},
		{`[{"anything-but":["rugby","tennis"]}]`, `"rugby"`, No},
		{`[{"anything-but":["rugby","tennis"]}]`, `["rugby","baseball"]`, Yes},
		{`[{"anything-but":["rugby","tennis"]}]`, `["rugby"]`, No},
		{`[{"anything-but":"order_cancelled"}]`, `"order_placed"`, Yes},
		{`[{"anything-but":{"prefix":"order-"}}]`, `"order_number"`, Yes},
		{`[{"anything-but":{"prefix":"order-"}}]`, `"order-cancelled"`, No},
		{`[{"anything-but":{"suffix":"ball"}}]`, `["baseball","basketball"]`, No},
		{`[{"anything-but":{"wildcard":"*ball"}}]`, `["hockey","rugby"]`, Yes},
		{`[{"anything-but":[100,500]}]`, `100.1`, Yes},
		{`[{"anything-but":[100,500]}]`, `100`, No},
		{`[{"anything-but":[100,500]}]`, `[100,50]`, Yes},
		{`[{"equals-ignore-case":"tennis"}]`, `"teNnis"`, Yes},
		{`[{"cidr":"10.0.0.0/24"}]`, `"10.0.0.255"`, Yes},
		{`[{"cidr":"10.0.0.0/24"}]`, `"10.1.1.0"`, No},
		{`[{"prefix":"bas"}]`, `"baseball"`, Yes},
		{`[{"prefix":"bas"}]`, `"rugby"`, No},
		{`[{"suffix":"ball"}]`, `"basketball"`, Yes},
		{`[{"wildcard":"*ball"}]`, `"baseball"`, Yes},
		{`[{"wildcard":"a*b*a"}]`, `"aba"`, Yes},
		{`[{"wildcard":"a*b*a"}]`, `"ab"`, No},
		{`[{"wildcard":"a*a"}]`, `"a"`, No},
		{`[301.5]`, `3.015e2`, Yes},
		{`[{"numeric":["=",301.5]}]`, `301.5`, Yes},
		{`[{"numeric":[">",0,"<=",150]}]`, `150`, Yes},
		{`[{"numeric":[">",0,"<=",150]}]`, `0`, No},
		{`[{"numeric":["<",0]}]`, `"abc"`, No},
		{`["a",{"numeric":[">=",100]}]`, `100`, Yes},
		{`[true,null]`, `null`, Yes},
		{`[{"exists":true}]`, `"fans"`, Yes},
		{`[{"exists":true}]`, `null`, No},
		{`[{"exists":false}]`, `"fans"`, No},
	} {
		got := inBody(`{"key":`+test.conditions+`}`, `{"key":`+test.value+`}`)
		if got.Answer != test.want {
			t.Errorf("%s for %s = %+v, want %s", test.conditions, test.value, got, test.want)
		}
	}
}

func TestAttributes(t *testing.T) {
	sample := []Attribute{text("store", "example_corp"), text("event", "order_placed"), array("customer_interests", `["soccer","rugby","hockey"]`), number("price_usd", "210.75")}
	for _, test := range []struct {
		policy     string
		attributes []Attribute
		want       Recipient
	}{
		{`{"store":["example_corp"],"event":[{"anything-but":"order_cancelled"}],"customer_interests":["rugby","football","baseball"],"price_usd":[{"numeric":[">=",100]}]}`, sample, Recipient{Answer: Yes}},
		{`{"store":["example_corp"],"encrypted":[false],"event":["order_placed"]}`, sample, Recipient{No, ReasonMissing, "encrypted"}},
		{`{"store":["example_corp"],"event":["order_cancelled"]}`, sample, Recipient{No, ReasonDifferent, "event"}},
		{`{"gone":[{"anything-but":["a"]}]}`, sample, Recipient{No, ReasonMissing, "gone"}},
		{`{"gone":[{"exists":false}]}`, sample, Recipient{Answer: Yes}},
		{`{"gone":[{"exists":false}]}`, nil, Recipient{No, ReasonMissing, "gone"}},
		{`{"store":{"name":["a"]}}`, sample, Recipient{Unsure, ReasonUnknown, "store"}},
		{`{"event":["order_placed"]}`, []Attribute{number("event", "many")}, Recipient{Answer: Unsure, Reason: ReasonUnknown}},
		{`{"event":["order_placed"]}`, []Attribute{array("event", "a, b")}, Recipient{Answer: Unsure, Reason: ReasonUnknown}},
	} {
		if got := inAttributes(test.policy, test.attributes...); got != test.want {
			t.Errorf("%s = %+v, want %+v", test.policy, got, test.want)
		}
	}
}

func TestAlternatives(t *testing.T) {
	const policy = `{"source":["aws.cloudwatch"],"$or":[{"metricName":["CPUUtilization"]},{"namespace":["AWS/EC2"]}]}`
	for body, want := range map[string]Recipient{
		`{"source":"aws.cloudwatch","metricName":"CPUUtilization"}`: {Answer: Yes},
		`{"source":"aws.cloudwatch","namespace":"AWS/EC2"}`:         {Answer: Yes},
		`{"source":"aws.cloudwatch","namespace":"AWS/ECS"}`:         {No, ReasonMissing, "metricName"},
		`{"source":"other","namespace":"AWS/EC2"}`:                  {No, ReasonDifferent, "source"},
	} {
		if got := inBody(policy, body); got != want {
			t.Errorf("%s = %+v, want %+v", body, got, want)
		}
	}
	// With a reserved word, or a single object, it is a key like any other.
	for _, policy := range []string{`{"$or":[{"numeric":123},{"prefix":"abc"}]}`, `{"$or":[{"a":["b"]}]}`} {
		if got := inBody(policy, `{"a":"b"}`); got != (Recipient{No, ReasonMissing, "$or"}) {
			t.Errorf("%s = %+v", policy, got)
		}
	}
}

func TestNestedKeys(t *testing.T) {
	const policy = `{"detail":{"scope":["Service"],"$or":[{"a":["1"]},{"b":{"c":[{"exists":false}]}}]}}`
	for body, want := range map[string]Recipient{
		`{"detail":{"scope":"Service","a":"1","b":{"c":"x"}}}`: {Answer: Yes},
		`{"detail":{"scope":"Service"}}`:                       {Answer: Yes},
		`{"detail":{"scope":"Task"}}`:                          {No, ReasonDifferent, "detail.scope"},
		`{}`:                                                   {No, ReasonMissing, "detail.scope"},
		`{"detail":[{"scope":"Service"}]}`:                     {Unsure, ReasonUnknown, "detail"},
	} {
		if got := inBody(policy, body); got != want {
			t.Errorf("%s = %+v, want %+v", body, got, want)
		}
	}
}

func TestDoesNotGuess(t *testing.T) {
	for _, test := range [][2]string{
		{`[5]`, `"5"`}, {`["5"]`, `5`}, {`[true]`, `"true"`}, {`[{"numeric":["=",5]}]`, `"5"`}, {`[{"anything-but":[5]}]`, `"5"`},
		{`[{"exists":false}]`, `null`}, {`[{"exists":true}]`, `{"a":1}`}, {`["a"]`, `[["a"]]`}, {`["a"]`, `{"b":"a"}`},
		{`[{"new-operator":"a"}]`, `"a"`}, {`[{"prefix":"a","suffix":"b"}]`, `"ab"`}, {`[{"wildcard":"a\\*"}]`, `"a*"`},
		{`[{"numeric":["=",2000000000]}]`, `2000000000`}, {`[{"numeric":["~",5]}]`, `5`}, {`[{"numeric":["="]}]`, `5`}, {`[{"cidr":"local"}]`, `"10.0.0.1"`}, {`"a"`, `"a"`},
	} {
		if got := inBody(`{"key":`+test[0]+`}`, `{"key":`+test[1]+`}`); got != (Recipient{Unsure, ReasonUnknown, "key"}) {
			t.Errorf("%s for %s = %+v, want unsure", test[0], test[1], got)
		}
	}
	// What is certain counts more: another key does not fit, or another condition does.
	if got := inBody(`{"a":[5],"b":["x"]}`, `{"a":"5","b":"y"}`); got != (Recipient{No, ReasonDifferent, "b"}) {
		t.Errorf("with another key: %+v", got)
	}
	if got := inBody(`{"a":[5,{"exists":true}]}`, `{"a":"5"}`); got.Answer != Yes {
		t.Errorf("with another condition: %+v", got)
	}
}

func TestRecipients(t *testing.T) {
	s, _ := newFixture(t)
	const policy = `{"type":["created"]}`
	got := s.Recipients([]SubscriptionDetails{
		{}, {FilterPolicy: policy, FilterScope: ScopeAttributes}, {FilterPolicy: policy, FilterScope: ScopeBody},
		{Subscription: Subscription{Pending: true}}, {Error: "denied"}, {FilterPolicy: "{", FilterScope: ScopeBody}, {FilterPolicy: policy, FilterScope: "New"},
	}, Draft{Body: "no JSON", Attributes: []Attribute{text("type", "created")}})
	want := []Recipient{
		{Answer: Yes}, {Answer: Yes}, {Answer: No, Reason: ReasonNoJSON}, {Answer: No, Reason: ReasonPending},
		{Answer: Unsure, Reason: ReasonUnknown}, {Answer: Unsure, Reason: ReasonUnknown}, {Answer: Unsure, Reason: ReasonUnknown},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Recipients =\n%+v, want\n%+v", got, want)
	}
	if got := inBody(policy, `["created"]`); got != (Recipient{Answer: Unsure, Reason: ReasonNoJSON}) {
		t.Errorf("for a list: %+v", got)
	}
}
