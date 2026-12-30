package signin

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	awssdk "github.com/aws/aws-sdk-go-v2/aws"

	"github.com/aluedtke7/cloudCommander/internal/stage"
)

const consolePage = "https://eu-central-1.console.aws.amazon.com/cloudwatch/home?region=eu-central-1#logsV2:log-groups/log-group/$252Fecs"

// federation is the endpoint of AWS that makes links to the console.
type federation struct {
	requests []*http.Request
	status   int
	answer   string
	location string // where to go instead
	err      error
}

func (f *federation) RoundTrip(r *http.Request) (*http.Response, error) {
	f.requests = append(f.requests, r)
	if f.err != nil {
		return nil, f.err
	}
	header := http.Header{}
	if f.location != "" {
		header.Set("Location", f.location)
	}
	return &http.Response{StatusCode: f.status, Status: http.StatusText(f.status), Header: header, Body: io.NopCloser(strings.NewReader(f.answer))}, nil
}

// consoleFixture has the profiles "user", with an access key, and "role", which
// assumes a role with it. It returns the addresses the browser has opened.
func consoleFixture(t *testing.T) (*fixture, *federation, *[]string) {
	t.Helper()
	f := newFixture(t)
	f.write(t, "credentials", "[user]\naws_access_key_id = key-"+devAccount+"\naws_secret_access_key = s\n")
	f.write(t, "config", "[profile role]\nsource_profile = user\nrole_arn = arn:aws:iam::"+prodAccount+":role/Operator\n")
	aws := &federation{status: http.StatusOK, answer: `{"SigninToken":"to+ken"}`}
	f.clients.web = &http.Client{Transport: aws}
	var opened []string
	f.OpenBrowser = func(address string) error { opened = append(opened, address); return nil }
	return f, aws, &opened
}

func profileStage(name string) stage.Stage {
	return stage.Stage{Name: name, Region: "eu-central-1", Login: stage.Login{Method: stage.MethodProfile, Profile: name}}
}

func TestConsoleSignsInWithARole(t *testing.T) {
	f, aws, opened := consoleFixture(t)
	st := f.add(t, profileStage("role"), "", "")
	if err := f.OpenConsole(t.Context(), st.ID, consolePage); err != nil || len(*opened) != 1 || len(aws.requests) != 1 {
		t.Fatalf("OpenConsole: %v, opened %q", err, *opened)
	}
	asked := aws.requests[0].URL
	var session map[string]string
	if err := json.Unmarshal([]byte(asked.Query().Get("Session")), &session); err != nil {
		t.Fatal(err)
	}
	if asked.Host != "signin.aws.amazon.com" || asked.Query().Get("Action") != "getSigninToken" || asked.Query().Has("SessionDuration") ||
		session["sessionId"] != "key-"+prodAccount || session["sessionKey"] != "s" || session["sessionToken"] != "role" {
		t.Errorf("asked for %v with %v", asked, session)
	}
	u, err := url.Parse((*opened)[0])
	if err != nil {
		t.Fatal(err)
	}
	if q := u.Query(); u.Host != "signin.aws.amazon.com" || u.Path != "/federation" || q.Get("Action") != "login" || q.Get("Destination") != consolePage || q.Get("SigninToken") != "to+ken" {
		t.Errorf("opened %s", u)
	}
}

func TestConsoleSessionLastsLongEnough(t *testing.T) {
	f, _, opened := consoleFixture(t)
	f.aws.roleLife = 20 * time.Minute
	st := f.add(t, profileStage("role"), "", "")
	before := f.aws.assumed
	f.aws.roleLife = time.Hour
	for range 2 {
		if err := f.OpenConsole(t.Context(), st.ID, consolePage); err != nil {
			t.Fatal(err)
		}
	}
	// The first time, the credentials were about to end. The second time, they were new.
	if got := f.aws.assumed - before; got != 1 || len(*opened) != 2 {
		t.Errorf("the role was assumed %d more times, want 1; opened %d pages", got, len(*opened))
	}
}

func TestConsoleFollowsNoRedirect(t *testing.T) {
	f, aws, opened := consoleFixture(t)
	st := f.add(t, profileStage("role"), "", "")
	aws.status, aws.location = http.StatusFound, "https://example.com/elsewhere"
	if err := f.OpenConsole(t.Context(), st.ID, consolePage); !errors.Is(err, errNoLoginToken) || len(aws.requests) != 1 || len(*opened) != 0 {
		t.Errorf("OpenConsole: %v, %d requests, opened %q", err, len(aws.requests), *opened)
	}
}

func TestConsoleSignsInAsAUser(t *testing.T) {
	f, aws, opened := consoleFixture(t)
	st := f.add(t, profileStage("user"), "", "")
	if err := f.OpenConsole(t.Context(), st.ID, consolePage); err != nil || len(*opened) != 1 || len(aws.requests) != 1 || len(f.aws.federated) != 1 {
		t.Fatalf("OpenConsole: %v, opened %q", err, *opened)
	}
	if in := f.aws.federated[0]; *in.Name != "cloudCommander" || !json.Valid([]byte(*in.Policy)) || *in.DurationSeconds != 3600 {
		t.Errorf("asked for %+v", in)
	}
	if session := aws.requests[0].URL.Query().Get("Session"); !strings.Contains(session, `"sessionToken":"user"`) {
		t.Errorf("signed in with %s", session)
	}
	if !strings.HasPrefix((*opened)[0], "https://signin.aws.amazon.com/federation?Action=login&") {
		t.Errorf("opened %s", (*opened)[0])
	}
}

func TestConsoleOpensEvenIfAUserMayNotSignIn(t *testing.T) {
	f, aws, opened := consoleFixture(t)
	st := f.add(t, profileStage("user"), "", "")
	f.aws.federation = errors.New("AccessDenied: sts:GetFederationToken")
	err := f.OpenConsole(t.Context(), st.ID, consolePage)
	if !errors.Is(err, errNoUserLink) || !strings.Contains(err.Error(), "sts:GetFederationToken") || len(*opened) != 1 || (*opened)[0] != consolePage || len(aws.requests) != 0 {
		t.Errorf("OpenConsole: %v, opened %q", err, *opened)
	}
}

func TestConsoleDoesNotOpenAfterwards(t *testing.T) {
	f, _, opened := consoleFixture(t)
	st := f.add(t, profileStage("user"), "", "")
	ctx, cancel := context.WithCancel(t.Context())
	f.aws.federation = context.Canceled
	cancel()
	if err := f.OpenConsole(ctx, st.ID, consolePage); err == nil || len(*opened) != 0 {
		t.Errorf("OpenConsole: %v, opened %q", err, *opened)
	}
}

func TestFederatedNames(t *testing.T) {
	f, _, _ := consoleFixture(t)
	for identity, want := range map[string]string{
		"arn:aws:iam::111122223333:user/team/anna@example.com":         "anna@example.com",
		"arn:aws:iam::111122223333:user/" + strings.Repeat("long", 16): strings.Repeat("long", 8),
		"arn:aws:iam::111122223333:user/x":                             "cloudCommander", // too short for AWS
		"arn:aws:iam::111122223333:root":                               "root",
	} {
		if _, err := f.federate(t.Context(), "eu-central-1", awssdk.Credentials{AccessKeyID: "key", SecretAccessKey: "s"}, identity); err != nil {
			t.Fatal(err)
		}
		if got := *f.aws.federated[len(f.aws.federated)-1].Name; got != want {
			t.Errorf("name for %s = %q, want %q", identity, got, want)
		}
	}
}

func TestConsoleThroughThePortal(t *testing.T) {
	f, aws, opened := consoleFixture(t)
	f.write(t, "config", "[profile sso]\nsso_start_url = "+startURL+"\nsso_region = eu-central-1\nsso_account_id = "+devAccount+"\nsso_role_name = Read Only\n"+
		"[profile chained]\nsource_profile = sso\nrole_arn = arn:aws:iam::"+prodAccount+":role/Operator\n")
	open := f.OpenBrowser
	f.tokens.open = f.browser
	direct, chained := f.add(t, profileStage("sso"), "", ""), f.add(t, profileStage("chained"), "", "")
	f.OpenBrowser = open
	want := startURL + "/#/console?account_id=" + devAccount + "&role_name=Read%20Only&destination=https%3A%2F%2Feu-central-1.console.aws.amazon.com%2Fcloudwatch%2Fhome%3Fregion%3Deu-central-1%23logsV2%3Alog-groups%2Flog-group%2F%24252Fecs"
	if err := f.OpenConsole(t.Context(), direct.ID, consolePage); err != nil || len(*opened) != 1 || (*opened)[0] != want || len(aws.requests) != 0 {
		t.Errorf("OpenConsole: %v, opened %q, want %q", err, *opened, want)
	}
	// The portal does not know the role that comes afterwards.
	if err := f.OpenConsole(t.Context(), chained.ID, consolePage); err != nil || len(aws.requests) != 1 {
		t.Errorf("with a role after that: %v, opened %q", err, *opened)
	}
}

func TestPortalLink(t *testing.T) {
	for start, want := range map[string]string{
		"https://example.awsapps.com/start/":                                "https://example.awsapps.com/start/#/console?",
		"https://example.awsapps.com/start#/":                               "https://example.awsapps.com/start/#/console?",
		"https://ssoins-1.portal.eu-central-1.app.aws":                      "https://ssoins-1.portal.eu-central-1.app.aws/#/console?",
		"https://identitycenter.amazonaws.com/ssoins-1234567890abcdef":      "",
		"https://awsapps.com.example.com/start":                             "",
		"https://start.us-gov-west-1.us-gov-home.awsapps.com/directory/org": "https://start.us-gov-west-1.us-gov-home.awsapps.com/directory/org/#/console?",
	} {
		got, ok := portal{start, devAccount, "ReadOnly"}.link(consolePage)
		if ok != (want != "") || !strings.HasPrefix(got, want) {
			t.Errorf("%s: %q, %t, want %q", start, got, ok, want)
		}
	}
}

func TestConsoleErrorsKeepSecrets(t *testing.T) {
	f, aws, opened := consoleFixture(t)
	st := f.add(t, profileStage("role"), "", "")
	broken := errors.New("no network")
	for name, set := range map[string]func(){
		"no connection": func() { aws.err = broken },
		"refused":       func() { aws.err, aws.status = nil, http.StatusBadRequest },
		"no token":      func() { aws.err, aws.status, aws.answer = nil, http.StatusOK, "{}" },
		"no JSON":       func() { aws.err, aws.status, aws.answer = nil, http.StatusOK, "<html>" },
	} {
		set()
		err := f.OpenConsole(t.Context(), st.ID, consolePage)
		if !errors.Is(err, errNoLoginToken) || len(*opened) != 0 {
			t.Errorf("%s: %v, opened %q", name, err, *opened)
			continue
		}
		if text := err.Error(); strings.Contains(text, "Session") || strings.Contains(text, "key-") || strings.Contains(text, "federation") {
			t.Errorf("%s: the error contains the request: %s", name, text)
		}
	}
}

func TestConsoleNeedsASignInAndAPage(t *testing.T) {
	f, _, opened := consoleFixture(t)
	st := f.add(t, profileStage("role"), "", "")
	for _, page := range []string{
		"", "http://eu-central-1.console.aws.amazon.com/", "https://console.aws.amazon.com.example.com/", "https://evilconsole.aws.amazon.com/",
		"https://user@console.aws.amazon.com/", "https://console.aws.amazon.com:8443/", "file:///etc/hosts", "https://example.com/#https://console.aws.amazon.com", "https://console.aws.amazon.com\n",
	} {
		if err := f.OpenConsole(t.Context(), st.ID, page); !errors.Is(err, errNoConsole) {
			t.Errorf("%q: %v", page, err)
		}
	}
	for _, page := range []string{"https://console.amazonaws.cn/x", "https://console.amazonaws-us-gov.com/x"} {
		if !isConsole(page) {
			t.Errorf("%q does not count as the console", page)
		}
	}
	if err := f.OpenConsole(t.Context(), "gone", consolePage); !errors.Is(err, stage.ErrUnknown) {
		t.Errorf("unknown stage: %v", err)
	}
	f.restart(t) // nothing is checked yet
	f.OpenBrowser = func(address string) error { *opened = append(*opened, address); return nil }
	if err := f.OpenConsole(t.Context(), st.ID, consolePage); !errors.Is(err, ErrNotSignedIn) || len(*opened) != 0 {
		t.Errorf("not signed in: %v, opened %q", err, *opened)
	}
}
