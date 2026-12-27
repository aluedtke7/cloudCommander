package main

import (
	"context"
	"slices"
	"testing"

	"github.com/aluedtke7/cloudCommander/internal/catalog"
)

func TestSourceSortsByName(t *testing.T) {
	list := func(context.Context, string) ([]string, error) {
		return []string{"worker", "Api", "i-0a1b", "batch"}, nil
	}
	resources, err := source(list, func(name string) catalog.Resource { return catalog.Resource{Name: name} })(t.Context(), "dev")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, r := range resources {
		names = append(names, r.Name)
	}
	if want := []string{"Api", "batch", "i-0a1b", "worker"}; !slices.Equal(names, want) {
		t.Errorf("names %q, want %q", names, want)
	}
}
