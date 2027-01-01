package rds

import (
	"context"
	"maps"
	"reflect"
	"slices"
	"testing"

	"github.com/aluedtke7/cloudCommander/internal/uses"
)

func (f *fakeAWS) references(_ context.Context, _ string, names uses.Names) ([]uses.Reference, error) {
	var found []uses.Reference
	for _, name := range slices.Sorted(maps.Keys(f.atStart)) {
		found = append(found, uses.Reference{Kind: uses.Service, ARN: "api", Name: "api", Variable: name, Value: f.atStart[name], AtStart: true})
	}
	for _, name := range slices.Sorted(maps.Keys(f.variables)) {
		if value, ok := names.Find(f.variables[name]); ok {
			found = append(found, uses.Reference{Kind: uses.Function, ARN: name, Name: name, Variable: name, Value: value})
		}
	}
	return found, f.denied["references"]
}

const (
	host      = "orders.cluster-c7example.eu-central-1.rds.amazonaws.com"
	secretARN = "arn:aws:secretsmanager:eu-central-1:111122223333:secret:rds!cluster-0a1b-AbCdEf"
)

func TestPartOf(t *testing.T) {
	for value, want := range map[string]string{
		host: host, "Orders.C7.eu-central-1.RDS.amazonaws.com:5432": "orders.c7.eu-central-1.rds.amazonaws.com",
		"postgres://app:hunter2@" + host + ":5432/shop?sslmode=require": host,
		"host=" + host + ";password=hunter2":                            host,
		"a.x.rds.amazonaws.com, b.x.rds.amazonaws.com":                  "a.x.rds.amazonaws.com b.x.rds.amazonaws.com",
		"orders.c7.rds.cn-north-1.amazonaws.com.cn:3306":                "orders.c7.rds.cn-north-1.amazonaws.com.cn",
		secretARN: secretARN, "rds!cluster-0a1b": "rds!cluster-0a1b",
		"": "", "hunter2": "", "db.example.com": "", "rds.amazonaws.com": "", "arn:aws:secretsmanager:x with hunter2": "",
	} {
		if got := partOf(value); got != want {
			t.Errorf("partOf(%q) = %q, want %q", value, got, want)
		}
	}
}

func TestUses(t *testing.T) {
	s, f := newFixture(t)
	f.variables = map[string]string{
		"by-host": host, "by-url": "jdbc:postgresql://" + host + "/shop", "by-secret": secretARN, "by-secret-name": "rds!cluster-0a1b",
		"other-host": "other.cluster-c7example.eu-central-1.rds.amazonaws.com", "other-secret": "arn:aws:secretsmanager:eu-central-1:111122223333:secret:rds!cluster-0a1b2c-AbCdEf", "nothing": "x",
	}
	f.atStart = map[string]string{"PASSWORD": secretARN + ":password::", "PARAMETER": "rds!cluster-0a1b", "OTHER": "arn:aws:secretsmanager:eu-central-1:111122223333:secret:x-AbCdEf"}
	names := func(hosts []string, secret string) map[string][]string {
		got, err := s.Uses(t.Context(), "dev", hosts, secret, true)
		if err != nil || got.Uses == nil {
			t.Fatalf("Uses = %+v, %v", got, err)
		}
		found := map[string][]string{}
		for _, use := range got.Uses {
			found[use.Name] = use.Variables
		}
		return found
	}
	want := map[string][]string{"api": {"PASSWORD"}, "by-host": {"by-host"}, "by-url": {"by-url"}, "by-secret": {"by-secret"}, "by-secret-name": {"by-secret-name"}}
	if got := names([]string{"orders-1.c7example.eu-central-1.rds.amazonaws.com", host}, secretARN); !reflect.DeepEqual(got, want) {
		t.Errorf("uses = %v, want %v", got, want)
	}
	if got := names(nil, ""); len(got) != 0 {
		t.Errorf("a database without endpoint and secret: %v", got)
	}
}

func TestMerged(t *testing.T) {
	api := uses.Use{Kind: uses.Service, ARN: "api", Name: "api", Cluster: "shop", Variables: []string{"PASSWORD"}, AtStart: true}
	other, host := api, api
	other.Cluster = "tools"
	host.AtStart, host.Variables = false, []string{"HOST", "PASSWORD"}
	got := merged([]uses.Use{api, host, other})
	if len(got) != 2 || !slices.Equal(got[0].Variables, []string{"HOST", "PASSWORD"}) || got[0].AtStart || got[1].Cluster != "tools" {
		t.Errorf("merged = %+v", got)
	}
}
