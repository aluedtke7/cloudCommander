package elasticache

import (
	"context"
	"maps"
	"slices"
	"testing"

	"github.com/aluedtke7/cloudCommander/internal/uses"
)

func (f *fakeAWS) references(_ context.Context, _ string, names uses.Names) ([]uses.Reference, error) {
	found := []uses.Reference{{Kind: uses.Service, Name: "at-start", Value: "cart.x.euc1.cache.amazonaws.com", AtStart: true}}
	for _, name := range slices.Sorted(maps.Keys(f.variables)) {
		if value, ok := names.Find(f.variables[name]); ok {
			f.kept = append(f.kept, value)
			found = append(found, uses.Reference{Kind: uses.Function, ARN: name, Name: name, Variable: name, Value: value})
		}
	}
	return found, f.denied["references"]
}

func TestUses(t *testing.T) {
	s, f := newFixture(t)
	f.variables = map[string]string{
		"host": "Cart.x.euc1.cache.amazonaws.com", "url": "rediss://app:hunter2@master.cart.x.euc1.cache.amazonaws.com:6379/0",
		"list": "a.x.0001.euc1.cache.amazonaws.com:11211,cart.x.euc1.cache.amazonaws.com:11211", "china": "cart.x.cnn1.cache.amazonaws.com.cn",
		"other": "catalog.x.euc1.cache.amazonaws.com", "nothing": "hunter2", "own name": "redis.example.com",
	}
	got, err := s.Uses(t.Context(), "dev", []string{"cart.x.euc1.cache.amazonaws.com", "master.cart.x.euc1.cache.amazonaws.com", "cart.x.cnn1.cache.amazonaws.com.cn"}, true)
	if err != nil || got.Error != "" {
		t.Fatalf("Uses: %+v, %v", got, err)
	}
	var names []string
	for _, use := range got.Uses {
		names = append(names, use.Name)
	}
	if !slices.Equal(names, []string{"china", "host", "list", "url"}) {
		t.Errorf("uses = %v", names)
	}
	want := []string{"cart.x.cnn1.cache.amazonaws.com.cn", "cart.x.euc1.cache.amazonaws.com", "a.x.0001.euc1.cache.amazonaws.com cart.x.euc1.cache.amazonaws.com", "catalog.x.euc1.cache.amazonaws.com", "master.cart.x.euc1.cache.amazonaws.com"}
	if !slices.Equal(f.kept, want) {
		t.Errorf("kept %q, want %q", f.kept, want)
	}
	if got, err := s.Uses(t.Context(), "dev", nil, false); err != nil || got.Uses == nil || len(got.Uses) != 0 {
		t.Errorf("a cache without an endpoint: %+v, %v", got, err)
	}
	f.denied["references"] = errDenied
	if got, err := s.Uses(t.Context(), "dev", nil, true); err != nil || got.Error == "" {
		t.Errorf("without permission: %+v, %v", got, err)
	}
}
