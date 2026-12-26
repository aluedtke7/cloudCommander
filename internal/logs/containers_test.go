package logs

import (
	"path/filepath"
	"slices"
	"strconv"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
)

func TestContainersAreRemembered(t *testing.T) {
	path := filepath.Join(t.TempDir(), "containers.json")
	open := func() *Service {
		s, err := New(func(string) (aws.Config, error) { return aws.Config{}, nil }, path, nil)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	s := open()
	choose := func(chosen string, offered ...string) {
		t.Helper()
		if err := s.ChooseContainer("dev", "orders", chosen, offered); err != nil {
			t.Fatal(err)
		}
	}
	want := func(names ...string) {
		t.Helper()
		if got := s.Containers("dev", "orders"); !slices.Equal(got, names) {
			t.Errorf("containers = %q, want %q", got, names)
		}
	}
	want()
	choose("app", "app", "sidecar")
	choose("import", "import", "sidecar") // another step with another task
	want("import", "app")
	choose("sidecar", "app", "sidecar")
	want("sidecar", "import")
	s = open()
	want("sidecar", "import")
	choose("", "import", "sidecar")
	want()
	if got := s.Containers("prod", "orders"); len(got) != 0 {
		t.Errorf("another stage has %q", got)
	}
	for i := range 30 {
		choose(strconv.Itoa(i), strconv.Itoa(i))
	}
	if got := s.Containers("dev", "orders"); len(got) != maxRemembered || got[0] != "29" {
		t.Errorf("containers = %q", got)
	}
}
