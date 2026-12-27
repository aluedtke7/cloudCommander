package catalog

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"testing"
	"testing/synctest"
	"time"
)

type fixture struct {
	*Service
	path      string
	resources map[string][]Resource // by stage
	err       error
	reads     int
	told      []Favourite
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{path: filepath.Join(t.TempDir(), "favourites.json"), resources: map[string][]Resource{}}
	f.open(t)
	return f
}

func (f *fixture) open(t *testing.T) {
	t.Helper()
	source := func(_ context.Context, stageID string) ([]Resource, error) {
		f.reads++
		return f.resources[stageID], f.err
	}
	var err error
	f.Service, err = New(map[Kind]Source{ECSService: source}, f.path, func(all []Favourite) { f.told = all })
	if err != nil {
		t.Fatal(err)
	}
}

func service(cluster, name string) Resource {
	return Resource{Kind: ECSService, ID: cluster + "/" + name, Name: name, Parent: "arn:cluster/" + cluster}
}

func TestNamesAreReadAgainLater(t *testing.T) {
	f := newFixture(t)
	synctest.Test(t, func(t *testing.T) {
		for range 2 {
			if _, err := f.Resources(t.Context(), "dev", ECSService); err != nil {
				t.Fatal(err)
			}
		}
		if f.reads != 1 {
			t.Errorf("%d reads, want 1", f.reads)
		}
		time.Sleep(lifetime)
		f.err = errors.New("expired")
		if _, err := f.Resources(t.Context(), "dev", ECSService); err == nil || f.reads != 2 {
			t.Errorf("old names after %d reads, error %v", f.reads, err)
		}
	})
}

func TestCounterpart(t *testing.T) {
	f := newFixture(t)
	f.resources["prod"] = []Resource{service("tools", "api"), service("orders", "api"), service("tools", "worker")}
	tests := map[string]struct {
		of   Resource
		want string
	}{
		"same cluster":  {service("orders", "api"), "orders/api"},
		"other cluster": {service("orders", "worker"), "tools/worker"},
		"none":          {service("orders", "cron"), ""},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			got, err := f.Counterpart(t.Context(), "prod", tt.of)
			if err != nil || got.Resource.ID != tt.want || got.Found != (tt.want != "") {
				t.Errorf("Counterpart = %+v, %v, want %q", got, err, tt.want)
			}
		})
	}
}

func TestCounterpartFindsNewResources(t *testing.T) {
	f := newFixture(t)
	if _, err := f.Resources(t.Context(), "prod", ECSService); err != nil {
		t.Fatal(err)
	}
	f.resources["prod"] = []Resource{service("orders", "api")}
	if got, err := f.Counterpart(t.Context(), "prod", service("orders", "api")); err != nil || !got.Found {
		t.Errorf("Counterpart = %+v, %v", got, err)
	}
}

func TestFavourites(t *testing.T) {
	f := newFixture(t)
	api, worker := Favourite{"dev", service("orders", "api")}, Favourite{"prod", service("orders", "worker")}
	for _, change := range []struct {
		favourite Favourite
		on        bool
	}{{api, true}, {worker, true}, {worker, true}, {api, false}} {
		if err := f.SetFavourite(change.favourite, change.on); err != nil {
			t.Fatal(err)
		}
	}
	want := []Favourite{worker}
	if !slices.Equal(f.told, want) {
		t.Errorf("told %+v, want %+v", f.told, want)
	}
	f.open(t)
	if got := f.Favourites(); !slices.Equal(got, want) {
		t.Errorf("after a restart: %+v, want %+v", got, want)
	}
}

func TestForget(t *testing.T) {
	f := newFixture(t)
	read := func() []Resource {
		t.Helper()
		resources, err := f.Resources(t.Context(), "dev", ECSService)
		if err != nil {
			t.Fatal(err)
		}
		return resources
	}
	f.resources["dev"] = []Resource{service("old", "api")}
	read()
	f.resources["dev"] = []Resource{service("new", "api")}
	f.Forget()
	if got := read(); got[0].ID != "new/api" {
		t.Errorf("Resources = %+v, want those of the new account", got)
	}
}

func TestForgetWhileReading(t *testing.T) {
	f := newFixture(t)
	f.sources[ECSService] = func(context.Context, string) ([]Resource, error) {
		f.reads++
		if f.reads == 1 {
			f.Forget() // the stage changes before AWS answers
		}
		return nil, nil
	}
	for range 2 {
		if _, err := f.Resources(t.Context(), "dev", ECSService); err != nil {
			t.Fatal(err)
		}
	}
	if f.reads != 2 {
		t.Errorf("%d reads, the late answer must not be kept", f.reads)
	}
}

func TestFavouriteWithAnotherName(t *testing.T) {
	f := newFixture(t)
	instance := func(stage, id, name string) Favourite {
		return Favourite{stage, Resource{Kind: Instance, ID: id, Name: name}}
	}
	for _, favourite := range []Favourite{instance("dev", "i-1", "worker"), instance("dev", "i-2", "worker"), instance("prod", "i-1", "worker")} {
		if err := f.SetFavourite(favourite, true); err != nil {
			t.Fatal(err)
		}
	}
	// Another instance has got the same name since.
	if err := f.SetFavourite(instance("dev", "i-1", "worker (i-1)"), false); err != nil {
		t.Fatal(err)
	}
	if got, want := f.Favourites(), []Favourite{instance("dev", "i-2", "worker"), instance("prod", "i-1", "worker")}; !slices.Equal(got, want) {
		t.Errorf("Favourites = %+v, want %+v", got, want)
	}
}
