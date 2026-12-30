package stage

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func dev() Stage {
	return Stage{
		ID: "a", Name: "DEV", Color: ColorTeal, AccountID: "111122223333", Region: "eu-central-1", Protection: ProtectionConfirm,
		Login: Login{Method: MethodSSO, StartURL: "https://example.awsapps.com/start", SSORegion: "eu-central-1", RoleName: "ReadOnly"},
	}
}

func open(t *testing.T, path string) *Store {
	t.Helper()
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestStagesSurviveRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "stages.json")
	s := open(t, path)
	prod := dev()
	prod.ID, prod.Name = "b", "PROD"
	for _, stage := range []Stage{dev(), prod} {
		if _, err := s.Put(stage); err != nil {
			t.Fatal(err)
		}
	}
	changed := dev()
	changed.Region = "us-east-1"
	if _, err := s.Put(changed); err != nil {
		t.Fatal(err)
	}
	if got, want := open(t, path).All(), []Stage{changed, prod}; !reflect.DeepEqual(got, want) {
		t.Errorf("All = %+v, want %+v", got, want)
	}
	if err := s.Remove("a"); err != nil {
		t.Fatal(err)
	}
	if got, want := open(t, path).All(), []Stage{prod}; !reflect.DeepEqual(got, want) {
		t.Errorf("after Remove: %+v, want %+v", got, want)
	}
	if err := s.Remove("a"); err != ErrUnknown {
		t.Errorf("removing twice: %v, want ErrUnknown", err)
	}
}

func TestPathNameIsOnePart(t *testing.T) {
	s := open(t, filepath.Join(t.TempDir(), "stages.json"))
	typed := dev()
	typed.PathName = " /dev/ "
	if got, err := s.Put(typed); err != nil || got.PathName != "dev" {
		t.Errorf("PathName = %q, %v, want dev", got.PathName, err)
	}
}

func TestPutRejects(t *testing.T) {
	s := open(t, filepath.Join(t.TempDir(), "stages.json"))
	if _, err := s.Put(dev()); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*Stage){
		"no ID":            func(s *Stage) { s.ID = "" },
		"blank name":       func(s *Stage) { s.Name = "  " },
		"used name":        func(s *Stage) { s.Name = "dev" },
		"region":           func(s *Stage) { s.Region = "eu-central-1.evil.example/" },
		"account":          func(s *Stage) { s.AccountID = "1111-2222-3333" },
		"http start URL":   func(s *Stage) { s.Login.StartURL = "http://example.awsapps.com/start" },
		"SSO region":       func(s *Stage) { s.Login.SSORegion = "" },
		"no role":          func(s *Stage) { s.Login.RoleName = "" },
		"path":             func(s *Stage) { s.PathName = "shop/prod" },
		"unknown method":   func(s *Stage) { s.Login.Method = "password" },
		"no profile":       func(s *Stage) { s.Login = Login{Method: MethodProfile} },
		"malformed role":   func(s *Stage) { s.Login = Login{Method: MethodRole, Profile: "p", RoleARN: "Deploy"} },
		"no access key ID": func(s *Stage) { s.Login = Login{Method: MethodKey} },
	} {
		stage := dev()
		stage.ID, stage.Name = "new", "NEW"
		change(&stage)
		if _, err := s.Put(stage); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if got := s.All(); len(got) != 1 {
		t.Errorf("rejected stages were stored: %+v", got)
	}
}

func TestUnknownProtectionIsStrict(t *testing.T) {
	path := filepath.Join(t.TempDir(), "stages.json")
	if err := os.WriteFile(path, []byte(`[{"id":"a","protection":"none","color":"pink"}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	got := open(t, path).All()[0]
	if got.Protection != ProtectionType || got.Color != ColorGray {
		t.Errorf("protection %q, color %q", got.Protection, got.Color)
	}
}

func TestNewIDs(t *testing.T) {
	a, b := NewID(), NewID()
	if a == b || len(a) != 12 || strings.ToLower(a) != a {
		t.Errorf("NewID = %q, %q", a, b)
	}
}

func TestAllow(t *testing.T) {
	for _, tt := range []struct {
		protection Protection
		typed      string
		want       error
	}{
		{ProtectionReadOnly, "order-api", ErrReadOnly},
		{ProtectionConfirm, "", nil},
		{ProtectionType, "order-api", nil},
		{ProtectionType, "order-ap", ErrNotConfirmed},
		{ProtectionType, "", ErrNotConfirmed},
		{"", "", ErrNotConfirmed}, // never seen, but must not open the door
	} {
		if err := (Stage{Protection: tt.protection}).Allow("order-api", tt.typed); !errors.Is(err, tt.want) {
			t.Errorf("%q with %q: %v, want %v", tt.protection, tt.typed, err, tt.want)
		}
	}
	if err := (Stage{Protection: ProtectionType}).Allow("", ""); err == nil {
		t.Error("a resource without a name is allowed")
	}
}
