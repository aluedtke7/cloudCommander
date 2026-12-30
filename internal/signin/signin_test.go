package signin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/sso"
	ssotypes "github.com/aws/aws-sdk-go-v2/service/sso/types"
	"github.com/aws/aws-sdk-go-v2/service/ssooidc"
	oidctypes "github.com/aws/aws-sdk-go-v2/service/ssooidc/types"
	"github.com/aws/aws-sdk-go-v2/service/sts"
	ststypes "github.com/aws/aws-sdk-go-v2/service/sts/types"

	"github.com/aluedtke7/cloudCommander/internal/stage"
)

const (
	devAccount  = "111122223333"
	prodAccount = "444455556666"
	startURL    = "https://example.awsapps.com/start"
)

// fakeAWS is an AWS with one IAM Identity Center. Access keys name the account
// they belong to, such as "key-111122223333".
type fakeAWS struct {
	mu         sync.Mutex
	serial     int
	valid      map[string]bool // access and refresh tokens
	refreshErr error
	tokenLife  int32
	browsers   int // how often the user had to sign in
	refreshes  int
	registered int
	code       string // the only valid MFA code
	assumed    int
	roleLife   time.Duration
	federated  []*sts.GetFederationTokenInput
	federation error // why AWS refuses to federate a user
}

func newFakeAWS() *fakeAWS {
	return &fakeAWS{valid: map[string]bool{}, tokenLife: 3600, code: "123456", roleLife: time.Hour}
}

func (f *fakeAWS) next(kind string) *string {
	f.serial++
	return aws.String(fmt.Sprintf("%s-%d", kind, f.serial))
}

// endSession makes AWS reject all tokens.
func (f *fakeAWS) endSession() {
	f.mu.Lock()
	defer f.mu.Unlock()
	clear(f.valid)
}

func (f *fakeAWS) RegisterClient(_ context.Context, in *ssooidc.RegisterClientInput, _ ...func(*ssooidc.Options)) (*ssooidc.RegisterClientOutput, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.registered++
	if got := in.RedirectUris; !slices.Equal(got, []string{"http://127.0.0.1/oauth/callback"}) {
		return nil, fmt.Errorf("redirect URIs %q", got)
	}
	return &ssooidc.RegisterClientOutput{
		ClientId: f.next("client"), ClientSecret: f.next("secret"),
		ClientSecretExpiresAt: time.Now().Add(90 * 24 * time.Hour).Unix(),
	}, nil
}

func (f *fakeAWS) CreateToken(_ context.Context, in *ssooidc.CreateTokenInput, _ ...func(*ssooidc.Options)) (*ssooidc.CreateTokenOutput, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	switch aws.ToString(in.GrantType) {
	case "authorization_code":
		if aws.ToString(in.Code) != "good" || len(aws.ToString(in.CodeVerifier)) < 43 {
			return nil, &oidctypes.InvalidGrantException{}
		}
	case "refresh_token":
		f.refreshes++
		if f.refreshErr != nil {
			return nil, f.refreshErr
		}
		if !f.valid[aws.ToString(in.RefreshToken)] {
			return nil, &oidctypes.InvalidGrantException{}
		}
	}
	access, refresh := f.next("access"), f.next("refresh")
	f.valid[*access], f.valid[*refresh] = true, true
	return &ssooidc.CreateTokenOutput{AccessToken: access, RefreshToken: refresh, ExpiresIn: f.tokenLife}, nil
}

func (f *fakeAWS) authorise(token *string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.valid[aws.ToString(token)] {
		return &ssotypes.UnauthorizedException{}
	}
	return nil
}

func (f *fakeAWS) GetRoleCredentials(_ context.Context, in *sso.GetRoleCredentialsInput, _ ...func(*sso.Options)) (*sso.GetRoleCredentialsOutput, error) {
	if err := f.authorise(in.AccessToken); err != nil {
		return nil, err
	}
	return &sso.GetRoleCredentialsOutput{RoleCredentials: &ssotypes.RoleCredentials{
		AccessKeyId: aws.String("key-" + *in.AccountId), SecretAccessKey: aws.String("s"), SessionToken: aws.String("t"),
		Expiration: time.Now().Add(time.Hour).UnixMilli(),
	}}, nil
}

func (f *fakeAWS) ListAccounts(_ context.Context, in *sso.ListAccountsInput, _ ...func(*sso.Options)) (*sso.ListAccountsOutput, error) {
	if err := f.authorise(in.AccessToken); err != nil {
		return nil, err
	}
	if in.NextToken == nil {
		return &sso.ListAccountsOutput{
			AccountList: []ssotypes.AccountInfo{{AccountId: aws.String(prodAccount), AccountName: aws.String("orders-prod")}},
			NextToken:   aws.String("2"),
		}, nil
	}
	return &sso.ListAccountsOutput{AccountList: []ssotypes.AccountInfo{{AccountId: aws.String(devAccount), AccountName: aws.String("Orders-dev")}}}, nil
}

func (f *fakeAWS) ListAccountRoles(_ context.Context, in *sso.ListAccountRolesInput, _ ...func(*sso.Options)) (*sso.ListAccountRolesOutput, error) {
	if err := f.authorise(in.AccessToken); err != nil {
		return nil, err
	}
	return &sso.ListAccountRolesOutput{RoleList: []ssotypes.RoleInfo{{RoleName: aws.String("ReadOnly")}, {RoleName: aws.String("Admin")}}}, nil
}

type fakeSTS struct {
	*fakeAWS
	credentials aws.CredentialsProvider
}

func (f fakeSTS) GetCallerIdentity(ctx context.Context, _ *sts.GetCallerIdentityInput, _ ...func(*sts.Options)) (*sts.GetCallerIdentityOutput, error) {
	c, err := f.credentials.Retrieve(ctx)
	if err != nil {
		return nil, err
	}
	account, ok := strings.CutPrefix(c.AccessKeyID, "key-")
	if !ok {
		return nil, errors.New("InvalidClientTokenId")
	}
	arn := "arn:aws:sts::" + account + ":assumed-role/x"
	if c.SessionToken == "" {
		arn = "arn:aws:iam::" + account + ":user/x"
	}
	return &sts.GetCallerIdentityOutput{Account: &account, Arn: &arn}, nil
}

func (f fakeSTS) GetSessionToken(ctx context.Context, in *sts.GetSessionTokenInput, _ ...func(*sts.Options)) (*sts.GetSessionTokenOutput, error) {
	c, err := f.credentials.Retrieve(ctx)
	if err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if aws.ToString(in.TokenCode) != f.code {
		return nil, errors.New(codeRejected)
	}
	f.code = "" // each code works once
	return &sts.GetSessionTokenOutput{Credentials: &ststypes.Credentials{
		AccessKeyId: &c.AccessKeyID, SecretAccessKey: aws.String("s"), SessionToken: aws.String("mfa"),
		Expiration: aws.Time(time.Now().Add(time.Duration(*in.DurationSeconds) * time.Second)),
	}}, nil
}

func (f fakeSTS) GetFederationToken(ctx context.Context, in *sts.GetFederationTokenInput, _ ...func(*sts.Options)) (*sts.GetFederationTokenOutput, error) {
	c, err := f.credentials.Retrieve(ctx)
	if err != nil {
		return nil, err
	}
	if c.SessionToken != "" {
		return nil, errors.New("cannot call GetFederationToken with session credentials")
	}
	f.federated = append(f.federated, in)
	return &sts.GetFederationTokenOutput{Credentials: &ststypes.Credentials{AccessKeyId: &c.AccessKeyID, SecretAccessKey: aws.String("s"), SessionToken: aws.String("user")}}, f.federation
}

func (f fakeSTS) AssumeRole(ctx context.Context, in *sts.AssumeRoleInput, _ ...func(*sts.Options)) (*sts.AssumeRoleOutput, error) {
	c, err := f.credentials.Retrieve(ctx)
	if err != nil {
		return nil, err
	}
	if c.SessionToken != "" && aws.ToInt32(in.DurationSeconds) > 3600 {
		return nil, errors.New("the requested DurationSeconds exceeds the 1 hour session limit for roles assumed by role chaining")
	}
	if strings.HasSuffix(*in.RoleArn, "NeedsMFA") && c.SessionToken != "mfa" {
		return nil, errors.New("AccessDenied")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.assumed++
	return &sts.AssumeRoleOutput{Credentials: &ststypes.Credentials{
		AccessKeyId: aws.String("key-" + strings.Split(*in.RoleArn, ":")[4]), SecretAccessKey: aws.String("s"),
		SessionToken: aws.String("role"), Expiration: aws.Time(time.Now().Add(f.roleLife)),
	}, AssumedRoleUser: &ststypes.AssumedRoleUser{Arn: in.RoleArn, AssumedRoleId: aws.String("x")}}, nil
}

// memory is a keychain that encodes its values, like the real one.
type memory struct {
	mu     sync.Mutex
	values map[string]string
	err    error
}

func (m *memory) Get(key string, value any) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	data, ok := m.values[key]
	if m.err != nil || !ok {
		return false, m.err
	}
	return true, json.Unmarshal([]byte(data), value)
}

func (m *memory) Set(key string, value any) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	data, err := json.Marshal(value)
	m.values[key] = string(data)
	return errors.Join(m.err, err)
}

func (m *memory) Retry() {}

func (m *memory) Delete(key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err == nil {
		delete(m.values, key)
	}
	return m.err
}

func (m *memory) Keep(keys []string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for key := range m.values {
		if !slices.Contains(keys, key) {
			delete(m.values, key)
		}
	}
	return m.err
}

type fixture struct {
	*Service
	aws     *fakeAWS
	secrets *memory
	dir     string
	// answer is the query the browser comes back with, besides the state.
	answer url.Values
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{aws: newFakeAWS(), secrets: &memory{values: map[string]string{}}, dir: t.TempDir(), answer: url.Values{"code": {"good"}}}
	t.Setenv("AWS_CONFIG_FILE", filepath.Join(f.dir, "config"))
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", filepath.Join(f.dir, "credentials"))
	t.Setenv("AWS_EC2_METADATA_DISABLED", "true")
	f.restart(t)
	return f
}

// restart starts the app again, with the same files and keychain.
func (f *fixture) restart(t *testing.T) {
	t.Helper()
	store, err := stage.Open(filepath.Join(f.dir, "stages.json"))
	if err != nil {
		t.Fatal(err)
	}
	f.Service = newService(Options{
		Stages: store, Secrets: f.secrets, OpenBrowser: f.browser,
		Page:    func(success bool) (string, string) { return "<done>", fmt.Sprint(success) },
		Changed: func([]View) {},
		Log:     slog.New(slog.NewTextHandler(io.Discard, nil)),
	}, clients{
		oidc: func(string) oidcAPI { return f.aws },
		sso:  func(string) ssoAPI { return f.aws },
		sts:  func(_ string, c aws.CredentialsProvider) stsAPI { return fakeSTS{f.aws, c} },
	})
}

// browser is a user who signs in at once.
func (f *fixture) browser(address string) error {
	f.aws.mu.Lock()
	f.aws.browsers++
	f.aws.mu.Unlock()
	u, err := url.Parse(address)
	if err != nil {
		return err
	}
	query := u.Query()
	if u.Host != "oidc.eu-central-1.amazonaws.com" || u.Path != "/authorize" || query.Get("code_challenge") == "" {
		return fmt.Errorf("unexpected address %s", address)
	}
	answer := url.Values{"state": {query.Get("state")}}
	for key, values := range f.answer {
		answer[key] = values
	}
	go func() {
		if resp, err := http.Get(query.Get("redirect_uri") + "?" + answer.Encode()); err == nil {
			_ = resp.Body.Close()
		}
	}()
	return nil
}

func (f *fixture) write(t *testing.T, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(f.dir, name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func ssoStage(name, account string) stage.Stage {
	return stage.Stage{
		Name: name, AccountID: account, Region: "eu-central-1",
		Login: stage.Login{Method: stage.MethodSSO, StartURL: startURL, SSORegion: "eu-central-1", RoleName: "ReadOnly"},
	}
}

func (f *fixture) add(t *testing.T, st stage.Stage, secret, code string) stage.Stage {
	t.Helper()
	added, err := f.Add(t.Context(), st, secret, code)
	if err != nil {
		t.Fatalf("Add %s: %v", st.Name, err)
	}
	return added
}

func (f *fixture) states(t *testing.T, want ...State) {
	t.Helper()
	var got []State
	for _, view := range f.List() {
		got = append(got, view.Status.State)
	}
	if !slices.Equal(got, want) {
		t.Errorf("states = %q, want %q (%+v)", got, want, f.List())
	}
}

func TestTwoStagesShareOneSignIn(t *testing.T) {
	f := newFixture(t)
	f.add(t, ssoStage("DEV", devAccount), "", "")
	f.add(t, ssoStage("PROD", prodAccount), "", "")
	f.states(t, StateSignedIn, StateSignedIn)
	if f.aws.browsers != 1 {
		t.Errorf("browser opened %d times, want 1", f.aws.browsers)
	}
	if got := f.List()[1].Status.Identity; !strings.Contains(got, prodAccount) {
		t.Errorf("identity of PROD = %q", got)
	}

	f.restart(t)
	f.states(t, StateChecking, StateChecking)
	f.checkAll(t.Context())
	f.states(t, StateSignedIn, StateSignedIn)
	if f.aws.browsers != 1 {
		t.Error("restart required a new sign-in")
	}
}

func TestExpiredSessionAndRenewal(t *testing.T) {
	f := newFixture(t)
	dev := f.add(t, ssoStage("DEV", devAccount), "", "")
	f.add(t, ssoStage("PROD", prodAccount), "", "")
	f.write(t, "credentials", "[other]\naws_access_key_id = key-"+devAccount+"\naws_secret_access_key = s\n")
	f.add(t, stage.Stage{Name: "OTHER", Region: "eu-central-1", Login: stage.Login{Method: stage.MethodProfile, Profile: "other"}}, "", "")

	f.aws.endSession()
	f.restart(t)
	f.checkAll(t.Context())
	f.states(t, StateExpired, StateExpired, StateSignedIn)
	if step := f.List()[0].Status.Step; step != StepBrowser {
		t.Errorf("step = %q, want the browser", step)
	}

	if err := f.SignIn(t.Context(), dev.ID, ""); err != nil {
		t.Fatal(err)
	}
	f.states(t, StateSignedIn, StateSignedIn, StateSignedIn)
	if f.aws.browsers != 2 || f.aws.registered != 2 {
		t.Errorf("%d sign-ins, %d registrations, want 2 each", f.aws.browsers, f.aws.registered)
	}
}

func TestRenewOnStartOpensBrowserOnce(t *testing.T) {
	f := newFixture(t)
	f.add(t, ssoStage("DEV", devAccount), "", "")
	f.add(t, ssoStage("PROD", prodAccount), "", "")
	f.aws.endSession()
	f.restart(t)
	f.checkAll(t.Context())
	f.renewExpired(t.Context())
	f.states(t, StateSignedIn, StateSignedIn)
	if f.aws.browsers != 2 {
		t.Errorf("browser opened %d times, want 2", f.aws.browsers)
	}
}

func TestTokenIsRenewedInTheBackground(t *testing.T) {
	f := newFixture(t)
	f.aws.tokenLife = 60 // less than the margin, so every use renews it
	f.add(t, ssoStage("DEV", devAccount), "", "")
	if f.aws.refreshes == 0 || f.aws.browsers != 1 {
		t.Errorf("%d renewals, %d sign-ins", f.aws.refreshes, f.aws.browsers)
	}
	f.aws.refreshErr = errors.New("no network")
	f.restart(t)
	f.checkAll(t.Context())
	f.states(t, StateFailed)
	f.aws.refreshErr = nil
	f.checkAll(t.Context())
	f.states(t, StateSignedIn) // a network problem does not end the session
}

func TestSignInAfterFailureNeedsNoBrowser(t *testing.T) {
	f := newFixture(t)
	st := f.add(t, ssoStage("DEV", devAccount), "", "")
	f.secrets.err = errors.New("access denied")
	f.restart(t)
	f.checkAll(t.Context())
	f.states(t, StateFailed)
	f.secrets.err = nil
	if err := f.SignIn(t.Context(), st.ID, ""); err != nil {
		t.Fatal(err)
	}
	f.states(t, StateSignedIn)
	if f.aws.browsers != 1 {
		t.Errorf("browser opened %d times, want 1", f.aws.browsers)
	}
}

func TestDamagedStagesKeepSecrets(t *testing.T) {
	f := newFixture(t)
	f.add(t, ssoStage("DEV", devAccount), "", "")
	f.write(t, "stages.json", "[]")
	f.restart(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	f.Run(ctx, false)
	if len(f.secrets.values) != 1 {
		t.Error("starting without stages deleted the secrets")
	}
}

func TestLastNotificationIsCurrent(t *testing.T) {
	f := newFixture(t)
	for i := range 8 {
		f.add(t, ssoStage(fmt.Sprint("S", i), devAccount), "", "")
	}
	for range 20 {
		f.restart(t)
		var last []View // written under the lock of notify
		f.Changed = func(views []View) { last = views }
		f.checkAll(t.Context())
		if !reflect.DeepEqual(last, f.List()) {
			t.Fatal("the last notification is outdated")
		}
	}
}

func TestBrowserSignInFails(t *testing.T) {
	f := newFixture(t)
	for name, answer := range map[string]url.Values{
		"declined":   {"error": {"access_denied"}, "error_description": {"declined by user"}},
		"bad code":   {"code": {"bad"}},
		"no code":    {},
		"wrong user": {"code": {""}},
	} {
		f.answer = answer
		if _, err := f.Add(t.Context(), ssoStage("DEV", devAccount), "", ""); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if len(f.List()) != 0 {
		t.Error("stage was added without a sign-in")
	}

	f.answer = url.Values{"code": {"good"}, "state": {"forged"}}
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()
	if err := f.SignInSession(ctx, startURL, "eu-central-1"); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("forged state: err = %v, want it to be ignored", err)
	}
}

func TestSignInDoesNotBlockTheSession(t *testing.T) {
	f := newFixture(t)
	dev := f.add(t, ssoStage("DEV", devAccount), "", "")
	f.answer = url.Values{"state": {"forged"}} // the user never finishes
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error)
	go func() { done <- f.SignIn(ctx, dev.ID, "") }()
	if roles, err := f.Roles(t.Context(), startURL, "eu-central-1", devAccount); err != nil || !slices.Equal(roles, []string{"Admin", "ReadOnly"}) {
		t.Errorf("Roles = %q, %v", roles, err)
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Errorf("SignIn = %v, want it to be cancelled", err)
	}
}

func TestAccounts(t *testing.T) {
	f := newFixture(t)
	if got, err := f.Accounts(t.Context(), startURL, "eu-central-1"); got != nil || err != nil {
		t.Errorf("without a sign-in: %+v, %v", got, err)
	}
	if err := f.SignInSession(t.Context(), " "+startURL+" ", "eu-central-1"); err != nil {
		t.Fatal(err)
	}
	want := []Account{{devAccount, "Orders-dev"}, {prodAccount, "orders-prod"}}
	if got, err := f.Accounts(t.Context(), startURL, "eu-central-1"); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Accounts = %+v, %v, want %+v", got, err, want)
	}
	f.aws.endSession()
	if got, err := f.Accounts(t.Context(), startURL, "eu-central-1"); got != nil || err != nil {
		t.Errorf("after the session ended: %+v, %v", got, err)
	}
}

func TestProfiles(t *testing.T) {
	f := newFixture(t)
	if got, err := f.Profiles(t.Context()); err != nil || len(got) != 0 {
		t.Errorf("without files: %+v, %v", got, err)
	}
	f.write(t, "config", `
[default]
region = us-east-1
[profile base]
region = eu-central-1
[sso-session corp]
sso_start_url = `+startURL+`
sso_region = eu-central-1
[profile web]
sso_session = corp
sso_account_id = `+devAccount+`
sso_role_name = ReadOnly
[profile deploy]
role_arn = arn:aws:iam::`+prodAccount+`:role/NeedsMFA
source_profile = base
mfa_serial = arn:aws:iam::`+devAccount+`:mfa/anna
`)
	f.write(t, "credentials", "[base]\naws_access_key_id = key-"+devAccount+"\naws_secret_access_key = s\n")
	want := []Profile{{"base", "eu-central-1", false}, {"default", "us-east-1", false}, {"deploy", "", true}, {"web", "", false}}
	if got, err := f.Profiles(t.Context()); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Profiles = %+v, %v, want %+v", got, err, want)
	}

	profile := func(name string) stage.Stage {
		return stage.Stage{Name: name, Region: "eu-central-1", Login: stage.Login{Method: stage.MethodProfile, Profile: name}}
	}
	if got := f.add(t, profile("base"), "", ""); got.AccountID != devAccount {
		t.Errorf("account of base = %q", got.AccountID)
	}
	f.add(t, profile("web"), "", "")
	if f.aws.browsers != 1 {
		t.Errorf("SSO profile opened the browser %d times", f.aws.browsers)
	}
	if _, err := f.Add(t.Context(), profile("deploy"), "", "000000"); err == nil {
		t.Error("wrong MFA code was accepted")
	}
	if got := f.add(t, profile("deploy"), "", " 123456 "); got.AccountID != prodAccount {
		t.Errorf("account of deploy = %q", got.AccountID)
	}
	if _, err := f.Add(t.Context(), profile("missing"), "", ""); err == nil {
		t.Error("missing profile was accepted")
	}
}

// AWS limits a role that is assumed with temporary credentials to one hour,
// whatever the profile says.
func TestLongDurationWithRoleChaining(t *testing.T) {
	f := newFixture(t)
	role := func(account, source string) string {
		return "role_arn = arn:aws:iam::" + account + ":role/x\nsource_profile = " + source + "\nduration_seconds = 43200\n"
	}
	f.write(t, "config", "[profile web]\nsso_start_url = "+startURL+"\nsso_region = eu-central-1\nsso_account_id = "+devAccount+
		"\nsso_role_name = ReadOnly\n[profile from-sso]\n"+role(prodAccount, "web")+
		"[profile first]\n"+role(devAccount, "base")+"[profile from-role]\n"+role(prodAccount, "first")+
		"[profile from-mfa]\n"+role(prodAccount, "base")+"mfa_serial = arn:aws:iam::"+devAccount+":mfa/anna\n")
	f.write(t, "credentials", "[base]\naws_access_key_id = key-"+devAccount+"\naws_secret_access_key = s\n")
	for _, name := range []string{"from-sso", "from-role", "from-mfa"} {
		st := stage.Stage{Name: name, Region: "eu-central-1", Login: stage.Login{Method: stage.MethodProfile, Profile: name}}
		if added, err := f.Add(t.Context(), st, "", "123456"); err != nil || added.AccountID != prodAccount {
			t.Errorf("%s: account %q, %v", name, added.AccountID, err)
		}
	}
}

func TestRoleWithMFA(t *testing.T) {
	f := newFixture(t)
	f.write(t, "credentials", "[base]\naws_access_key_id = key-"+devAccount+"\naws_secret_access_key = s\n")
	st := f.add(t, stage.Stage{Name: "PROD", Region: "eu-central-1", Login: stage.Login{
		Method: stage.MethodRole, Profile: "base", RoleARN: "arn:aws:iam::" + prodAccount + ":role/NeedsMFA",
		MFASerial: "arn:aws:iam::" + devAccount + ":mfa/anna",
	}}, "", "123456")
	f.restart(t)
	f.checkAll(t.Context())
	f.states(t, StateSignedIn)
	status := f.List()[0].Status
	if status.Step != StepCode || status.Expires == nil || time.Until(*status.Expires) < 11*time.Hour {
		t.Errorf("status = %+v, want 12 hours left", status)
	}

	key := "mfa|" + st.Login.MFASerial
	if err := f.secrets.Set(key, mfaState{Expires: time.Now()}); err != nil {
		t.Fatal(err)
	}
	f.restart(t)
	f.checkAll(t.Context())
	f.states(t, StateExpired)
	if got := f.List()[0].Status.Device; got != st.Login.MFASerial {
		t.Errorf("device = %q, want %q", got, st.Login.MFASerial)
	}
	f.aws.code = "234567"
	if err := f.SignIn(t.Context(), st.ID, "234567"); err != nil {
		t.Fatal(err)
	}
	f.states(t, StateSignedIn)
}

func TestAccessKeyStaysInKeychain(t *testing.T) {
	f := newFixture(t)
	key := stage.Stage{Name: "KEY", Region: "eu-central-1", Login: stage.Login{Method: stage.MethodKey, AccessKeyID: "key-" + devAccount}}
	st := f.add(t, key, "hunter2", "")
	f.states(t, StateSignedIn)
	data, err := os.ReadFile(filepath.Join(f.dir, "stages.json"))
	if err != nil || strings.Contains(string(data), "hunter2") {
		t.Errorf("settings contain the secret, or: %v", err)
	}

	bad := key
	bad.Name, bad.Login.AccessKeyID = "BAD", "wrong"
	if _, err := f.Add(t.Context(), bad, "hunter3", ""); err == nil {
		t.Error("wrong key was accepted")
	}
	if len(f.secrets.values) != 1 {
		t.Errorf("secrets = %q, want only that of KEY", f.secrets.values)
	}
	if err := f.Remove(t.Context(), st.ID); err != nil || len(f.secrets.values) != 0 {
		t.Errorf("after Remove: %v, secrets = %q", err, f.secrets.values)
	}
}

func TestRemoveKeepsSharedSession(t *testing.T) {
	f := newFixture(t)
	dev := f.add(t, ssoStage("DEV", devAccount), "", "")
	f.add(t, ssoStage("PROD", prodAccount), "", "")
	if err := f.Remove(t.Context(), dev.ID); err != nil {
		t.Fatal(err)
	}
	f.restart(t)
	f.checkAll(t.Context())
	f.states(t, StateSignedIn)
}

func TestWrongAccountIsRejected(t *testing.T) {
	f := newFixture(t)
	f.write(t, "credentials", "[p]\naws_access_key_id = key-"+devAccount+"\naws_secret_access_key = s\n")
	st := stage.Stage{Name: "P", Region: "eu-central-1", Login: stage.Login{Method: stage.MethodProfile, Profile: "p"}}
	f.add(t, st, "", "")
	// The profile now points to another account, the stage must not follow.
	f.write(t, "credentials", "[p]\naws_access_key_id = key-"+prodAccount+"\naws_secret_access_key = s\n")
	f.restart(t)
	f.checkAll(t.Context())
	f.states(t, StateFailed)
}

func TestConfig(t *testing.T) {
	f := newFixture(t)
	f.write(t, "credentials", "[p]\naws_access_key_id = key-"+devAccount+"\naws_secret_access_key = s\n")
	st := f.add(t, stage.Stage{Name: "P", Region: "eu-west-1", Login: stage.Login{Method: stage.MethodProfile, Profile: "p"}}, "", "")
	cfg, err := f.Config(st.ID)
	if err != nil || cfg.Region != "eu-west-1" {
		t.Fatalf("Config = %+v, %v", cfg, err)
	}
	if c, err := cfg.Credentials.Retrieve(t.Context()); err != nil || c.AccessKeyID != "key-"+devAccount {
		t.Errorf("credentials = %+v, %v", c, err)
	}
	if got := f.SignedIn(); !slices.Equal(got, []string{st.ID}) {
		t.Errorf("SignedIn = %v, want %v", got, st.ID)
	}
	f.setStatus(f.entry(st), Status{State: StateChecking})
	if got := f.SignedIn(); len(got) != 1 {
		t.Error("a stage is forgotten while it is checked")
	}
	f.write(t, "credentials", "")
	if err := f.SignIn(t.Context(), st.ID, ""); err == nil {
		t.Error("signed in without a profile")
	}
	f.check(t.Context(), st, true)
	if got := f.SignedIn(); len(got) != 0 {
		t.Errorf("SignedIn = %v after the profile is gone", got)
	}
	if _, err := f.Config(st.ID); !errors.Is(err, ErrNotSignedIn) {
		t.Errorf("Config = %v after the profile is gone, want ErrNotSignedIn", err)
	}
	if _, err := f.Config("x"); !errors.Is(err, stage.ErrUnknown) {
		t.Errorf("Config = %v, want ErrUnknown", err)
	}
}

func TestConfigNoticesExpiredSession(t *testing.T) {
	f := newFixture(t)
	f.aws.tokenLife = 60
	st := f.add(t, ssoStage("DEV", devAccount), "", "")
	cfg, err := f.Config(st.ID)
	if err != nil {
		t.Fatal(err)
	}
	f.entry(st).provider = ssoRole{f.tokens, session{startURL, "eu-central-1"}, devAccount, "ReadOnly"} // without a cache
	if cfg, err = f.Config(st.ID); err != nil {
		t.Fatal(err)
	}
	changed := make(chan struct{}, 9)
	f.Changed = func([]View) { changed <- struct{}{} }
	f.entry(st).plan.provider = f.entry(st).provider
	f.aws.endSession()
	if _, err := cfg.Credentials.Retrieve(t.Context()); !errors.Is(err, errExpired) {
		t.Fatalf("err = %v, want an expired session", err)
	}
	<-changed
	f.states(t, StateExpired)
}

func TestSave(t *testing.T) {
	f := newFixture(t)
	st := f.add(t, ssoStage("DEV", devAccount), "", "")
	st.Name, st.Protection = "TEST", stage.ProtectionReadOnly
	if err := f.Save(t.Context(), st); err != nil {
		t.Fatal(err)
	}
	if got := f.List()[0]; got.Stage != st || got.Status.State != StateSignedIn {
		t.Errorf("after Save: %+v", got)
	}
	for name, change := range map[string]func(*stage.Stage){
		"account": func(s *stage.Stage) { s.AccountID = prodAccount },
		"address": func(s *stage.Stage) { s.Login.StartURL = "https://evil.example" },
		"ID":      func(s *stage.Stage) { s.ID = "x" },
	} {
		changed := st
		change(&changed)
		if err := f.Save(t.Context(), changed); err == nil {
			t.Errorf("%s could be changed", name)
		}
	}
}

func TestKeychainErrorIsShown(t *testing.T) {
	f := newFixture(t)
	f.add(t, ssoStage("DEV", devAccount), "", "")
	f.secrets.err = errors.New("access denied")
	f.restart(t)
	f.checkAll(t.Context())
	f.states(t, StateFailed)
	f.secrets.err = nil
	f.checkAll(t.Context())
	f.states(t, StateSignedIn)
}

// The real client wraps errors of the credentials it uses. The service must
// still recognise that the user has to sign in.
func TestAWSClientKeepsSignInErrors(t *testing.T) {
	for _, want := range []error{errSignedOut, errExpired} {
		provider := aws.NewCredentialsCache(aws.CredentialsProviderFunc(func(context.Context) (aws.Credentials, error) {
			return aws.Credentials{}, want
		}))
		_, err := awsClients().sts("eu-central-1", provider).AssumeRole(t.Context(), &sts.AssumeRoleInput{
			RoleArn: aws.String("arn:aws:iam::" + devAccount + ":role/x"), RoleSessionName: aws.String("x"),
		})
		if !errors.Is(err, want) {
			t.Errorf("err = %v, want it to wrap %v", err, want)
		}
	}
}

// AWS accepts every MFA code once, so all profiles of a device share a sign-in.
func TestProfilesOfOneDeviceShareTheCode(t *testing.T) {
	f := newFixture(t)
	f.write(t, "credentials", "[a]\naws_access_key_id = key-"+devAccount+"\naws_secret_access_key = s\n"+
		"[b]\naws_access_key_id = key-"+devAccount+"\naws_secret_access_key = s\n")
	serial := "mfa_serial = arn:aws:iam::" + devAccount + ":mfa/anna\n"
	f.write(t, "config", "[profile dev]\nsource_profile = a\nrole_arn = arn:aws:iam::"+devAccount+":role/NeedsMFA\n"+serial+
		"[profile prod]\nsource_profile = b\nrole_arn = arn:aws:iam::"+prodAccount+":role/NeedsMFA\n"+serial)
	f.add(t, stage.Stage{Name: "DEV", Region: "eu-central-1", Login: stage.Login{Method: stage.MethodProfile, Profile: "dev"}}, "", "123456")
	f.add(t, stage.Stage{Name: "PROD", Region: "eu-central-1", Login: stage.Login{Method: stage.MethodProfile, Profile: "prod"}}, "", "123456")
	f.states(t, StateSignedIn, StateSignedIn)
}

// connection answers requests in the order of its answers.
type connection struct {
	answers  []response
	requests int
}

type response struct {
	status     int
	code, text string
	date       time.Time
}

func (c *connection) Do(*http.Request) (*http.Response, error) {
	a := c.answers[c.requests]
	c.requests++
	body := "<ErrorResponse><Error><Code>" + a.code + "</Code><Message>" + a.text + "</Message></Error></ErrorResponse>"
	header := http.Header{"Date": {a.date.UTC().Format(http.TimeFormat)}}
	return &http.Response{StatusCode: a.status, Header: header, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func TestCodeIsNotUsedTwice(t *testing.T) {
	now := time.Now()
	rejected := response{http.StatusForbidden, "AccessDenied", "MultiFactorAuthentication failed with " + codeRejected + ".", now}
	for name, test := range map[string]struct {
		first        response
		wantRequests int
		wantRejected bool
	}{
		"rejected":     {rejected, 1, true},
		"broken":       {response{http.StatusBadGateway, "", "", now}, 1, false},
		"wrong clock":  {response{http.StatusForbidden, "RequestTimeTooSkewed", "", now.Add(time.Hour)}, 2, true},
		"other denial": {response{http.StatusForbidden, "AccessDenied", "not allowed", now}, 1, false},
	} {
		c := &connection{answers: []response{test.first, rejected}}
		m := mfa{
			service: &Service{clients: clients{sts: func(region string, provider aws.CredentialsProvider) stsAPI {
				return sts.New(sts.Options{Region: region, Credentials: provider, HTTPClient: c})
			}}},
			serial: "arn:aws:iam::" + devAccount + ":mfa/anna", region: "eu-central-1",
			base: credentials.NewStaticCredentialsProvider("a", "s", ""),
		}
		err := m.signIn(t.Context(), "123456")
		if err == nil || c.requests != test.wantRequests || errors.Is(err, errCodeRejected) != test.wantRejected {
			t.Errorf("%s: %d requests, err = %v", name, c.requests, err)
		}
	}
}

func TestCorrectedDeviceIsShown(t *testing.T) {
	f := newFixture(t)
	f.write(t, "credentials", "[base]\naws_access_key_id = key-"+devAccount+"\naws_secret_access_key = s\n")
	profile := func(device string) {
		f.write(t, "config", "[profile dev]\nsource_profile = base\nrole_arn = arn:aws:iam::"+devAccount+
			":role/NeedsMFA\nmfa_serial = arn:aws:iam::"+devAccount+":mfa/"+device+"\n")
	}
	profile("old")
	f.add(t, stage.Stage{Name: "DEV", Region: "eu-central-1", Login: stage.Login{Method: stage.MethodProfile, Profile: "dev"}}, "", "123456")
	if err := f.secrets.Keep(nil); err != nil {
		t.Fatal(err)
	}
	f.restart(t)
	f.checkAll(t.Context())
	f.states(t, StateSignedOut)
	profile("new")
	f.checkAll(t.Context())
	if got := f.List()[0].Status.Device; !strings.HasSuffix(got, ":mfa/new") {
		t.Errorf("device = %q, want the new one", got)
	}
}

func TestRemoveDeletesTheAccessKeyInAnyCase(t *testing.T) {
	f := newFixture(t)
	f.write(t, "credentials", "[p]\naws_access_key_id = key-"+devAccount+"\naws_secret_access_key = s\n")
	profile := stage.Stage{Name: "P", Region: "eu-central-1", Login: stage.Login{Method: stage.MethodProfile, Profile: "p"}}
	f.add(t, profile, "", "")
	key := stage.Stage{Name: "K", Region: "eu-central-1", Login: stage.Login{Method: stage.MethodKey, AccessKeyID: "key-" + devAccount}}
	added := f.add(t, key, "secret", "")
	f.write(t, "credentials", "") // nobody can tell any more which secrets P needs
	f.secrets.err = errors.New("denied")
	if err := f.Remove(t.Context(), added.ID); err == nil || len(f.List()) != 2 {
		t.Fatalf("the stage is gone although its key is not: %v", err)
	}
	f.secrets.err = nil
	if err := f.Remove(t.Context(), added.ID); err != nil {
		t.Fatal(err)
	}
	if _, ok := f.secrets.values[keySecret(added.ID)]; ok || len(f.List()) != 1 {
		t.Error("the access key is still in the keychain")
	}
}

func TestRenewedCredentialsMustKeepTheAccount(t *testing.T) {
	f := newFixture(t)
	f.write(t, "credentials", "[p]\naws_access_key_id = key-"+devAccount+"\naws_secret_access_key = s\n")
	st := f.add(t, stage.Stage{Name: "P", Region: "eu-central-1", Login: stage.Login{Method: stage.MethodProfile, Profile: "p"}}, "", "")
	account := devAccount
	// Stands for a program that the profile names.
	f.entry(st).provider = aws.CredentialsProviderFunc(func(context.Context) (aws.Credentials, error) {
		return aws.Credentials{AccessKeyID: "key-" + account, SecretAccessKey: "s"}, nil
	})
	cfg, err := f.Config(st.ID)
	if err != nil {
		t.Fatal(err)
	}
	if c, err := cfg.Credentials.Retrieve(t.Context()); err != nil || c.AccessKeyID == "" {
		t.Fatalf("Retrieve = %+v, %v", c, err)
	}
	account = prodAccount
	if c, err := cfg.Credentials.Retrieve(t.Context()); !errors.Is(err, errWrongAccount) || c.HasKeys() {
		t.Errorf("credentials of another account are handed out: %v", err)
	}
}

func TestRemoveWithoutTheKeychain(t *testing.T) {
	f := newFixture(t)
	f.write(t, "credentials", "[p]\naws_access_key_id = key-"+devAccount+"\naws_secret_access_key = s\n")
	st := f.add(t, stage.Stage{Name: "P", Region: "eu-central-1", Login: stage.Login{Method: stage.MethodProfile, Profile: "p"}}, "", "")
	f.secrets.err = errors.New("denied")
	if err := f.Remove(t.Context(), st.ID); err != nil || len(f.List()) != 0 {
		t.Errorf("a stage without a secret of its own stays: %v", err)
	}
	if err := f.Remove(t.Context(), st.ID); !errors.Is(err, stage.ErrUnknown) {
		t.Errorf("Remove of an unknown stage = %v", err)
	}
}
