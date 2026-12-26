package signin

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"html/template"
	"net"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ssooidc"
	oidctypes "github.com/aws/aws-sdk-go-v2/service/ssooidc/types"

	"github.com/aluedtke7/cloudCommander/internal/stage"
)

const (
	redirectPath = "/oauth/callback"
	ssoScope     = "sso:account:access"

	// browserTimeout is how long the user has to sign in.
	browserTimeout = 10 * time.Minute
	// expiryMargin renews credentials a little early, so none expires on its way.
	expiryMargin = 5 * time.Minute
)

// session is a sign-in to an IAM Identity Center. All stages with the same
// address share it.
type session struct{ startURL, region string }

func (s session) key() string { return "sso|" + s.startURL + "|" + s.region }

// ssoState is what the keychain keeps about a session. It is empty once the
// session has ended.
type ssoState struct {
	ClientID      string    `json:"clientId"`
	ClientSecret  string    `json:"clientSecret"`
	ClientExpires time.Time `json:"clientExpires"`
	AccessToken   string    `json:"accessToken,omitempty"`
	RefreshToken  string    `json:"refreshToken,omitempty"`
	Expires       time.Time `json:"expires"`
}

// tokens signs in to IAM Identity Center and keeps the sessions alive.
type tokens struct {
	secrets Secrets
	clients clients
	// open shows a web page in the user's browser.
	open func(url string) error
	// page returns what the browser shows once the user is done.
	page func(success bool) (title, text string)

	mu    sync.Mutex
	locks map[session]*sessionLock
}

type sessionLock struct {
	sync.Mutex // guards the state in the keychain

	browser  sync.Mutex // one sign-in at a time, guards signedIn
	signedIn time.Time  // when the user last signed in
}

func (t *tokens) lock(s session) *sessionLock {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.locks == nil {
		t.locks = map[session]*sessionLock{}
	}
	if t.locks[s] == nil {
		t.locks[s] = &sessionLock{}
	}
	return t.locks[s]
}

// token returns a valid access token, renewed if necessary. The error is
// errSignedOut or errExpired if the user has to sign in.
func (t *tokens) token(ctx context.Context, s session) (string, error) {
	l := t.lock(s)
	l.Lock()
	defer l.Unlock()
	var state ssoState
	found, err := t.secrets.Get(s.key(), &state)
	if err != nil {
		return "", err
	}
	if !found {
		return "", errSignedOut
	}
	if state.AccessToken != "" && time.Until(state.Expires) > expiryMargin {
		return state.AccessToken, nil
	}
	if state.RefreshToken == "" || time.Until(state.ClientExpires) <= 0 {
		return "", errExpired
	}
	out, err := t.clients.oidc(s.region).CreateToken(ctx, &ssooidc.CreateTokenInput{
		ClientId:     &state.ClientID,
		ClientSecret: &state.ClientSecret,
		GrantType:    aws.String("refresh_token"),
		RefreshToken: &state.RefreshToken,
	})
	if sessionOver(err) {
		return "", t.endLocked(s)
	}
	if err != nil {
		return "", fmt.Errorf("renew the session: %w", err)
	}
	state.take(out)
	if err := t.secrets.Set(s.key(), state); err != nil {
		return "", err
	}
	return state.AccessToken, nil
}

// end marks the session as over, unless its token was replaced in the meantime.
func (t *tokens) end(s session, accessToken string) error {
	l := t.lock(s)
	l.Lock()
	defer l.Unlock()
	var state ssoState
	if found, err := t.secrets.Get(s.key(), &state); err != nil || !found {
		return errors.Join(errExpired, err)
	}
	if state.AccessToken != accessToken {
		return errExpired
	}
	return t.endLocked(s)
}

// endLocked also drops the registration, it may be the reason for the end.
func (t *tokens) endLocked(s session) error {
	return errors.Join(errExpired, t.secrets.Set(s.key(), ssoState{}))
}

func (s *ssoState) take(out *ssooidc.CreateTokenOutput) {
	s.AccessToken = aws.ToString(out.AccessToken)
	s.Expires = time.Now().Add(time.Duration(out.ExpiresIn) * time.Second)
	// AWS may keep the refresh token instead of sending a new one.
	if out.RefreshToken != nil {
		s.RefreshToken = *out.RefreshToken
	}
}

func sessionOver(err error) bool {
	var (
		grant        *oidctypes.InvalidGrantException
		expired      *oidctypes.ExpiredTokenException
		client       *oidctypes.InvalidClientException
		unauthorized *oidctypes.UnauthorizedClientException
		denied       *oidctypes.AccessDeniedException
	)
	return errors.As(err, &grant) || errors.As(err, &expired) || errors.As(err, &client) ||
		errors.As(err, &unauthorized) || errors.As(err, &denied)
}

// signIn lets the user sign in with the browser. It uses the authorization code
// grant with PKCE, like the AWS CLI. If another stage signs in to the same
// session at the moment, it waits and shares the result.
func (t *tokens) signIn(ctx context.Context, s session) error {
	if err := stage.ValidateSession(s.startURL, s.region); err != nil {
		return err
	}
	started := time.Now()
	l := t.lock(s)
	// This may take minutes. Other stages can still use the session meanwhile.
	l.browser.Lock()
	defer l.browser.Unlock()
	if l.signedIn.After(started) {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, browserTimeout)
	defer cancel()

	client := t.clients.oidc(s.region)
	state, err := t.register(ctx, client, s)
	if err != nil {
		return err
	}
	out, err := t.authorize(ctx, client, s, state)
	if err != nil {
		return err
	}
	state.RefreshToken = ""
	state.take(out)
	l.Lock()
	err = t.secrets.Set(s.key(), state)
	l.Unlock()
	if err != nil {
		return err
	}
	l.signedIn = time.Now()
	return nil
}

// authorize sends the user to the browser and exchanges the code that comes
// back for a token.
func (t *tokens) authorize(ctx context.Context, client oidcAPI, s session, state ssoState) (*ssooidc.CreateTokenOutput, error) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	defer func() { _ = listener.Close() }()
	redirect := "http://" + listener.Addr().String() + redirectPath
	nonce, verifier := rand.Text(), rand.Text()+rand.Text()
	address, err := authorizeURL(ctx, s, state.ClientID, redirect, nonce, verifier)
	if err != nil {
		return nil, err
	}
	if err := t.open(address); err != nil {
		return nil, fmt.Errorf("open the browser: %w", err)
	}
	code, err := t.receive(ctx, listener, nonce)
	if err != nil {
		return nil, err
	}
	out, err := client.CreateToken(ctx, &ssooidc.CreateTokenInput{
		ClientId:     &state.ClientID,
		ClientSecret: &state.ClientSecret,
		GrantType:    aws.String("authorization_code"),
		Code:         &code,
		CodeVerifier: &verifier,
		RedirectUri:  &redirect,
	})
	if err != nil {
		return nil, fmt.Errorf("sign in: %w", err)
	}
	return out, nil
}

// register makes the app known to the Identity Center. A registration is valid
// for some months.
func (t *tokens) register(ctx context.Context, client oidcAPI, s session) (ssoState, error) {
	var state ssoState
	found, err := t.secrets.Get(s.key(), &state)
	if err != nil {
		return ssoState{}, err
	}
	if found && time.Until(state.ClientExpires) > 24*time.Hour {
		return state, nil
	}
	out, err := client.RegisterClient(ctx, &ssooidc.RegisterClientInput{
		ClientName:   aws.String("cloudCommander"),
		ClientType:   aws.String("public"),
		GrantTypes:   []string{"authorization_code", "refresh_token"},
		IssuerUrl:    &s.startURL,
		RedirectUris: []string{"http://127.0.0.1" + redirectPath},
		Scopes:       []string{ssoScope},
	})
	if err != nil {
		return ssoState{}, fmt.Errorf("register with IAM Identity Center: %w", err)
	}
	return ssoState{
		ClientID:      aws.ToString(out.ClientId),
		ClientSecret:  aws.ToString(out.ClientSecret),
		ClientExpires: time.Unix(out.ClientSecretExpiresAt, 0),
	}, nil
}

func authorizeURL(ctx context.Context, s session, clientID, redirect, nonce, verifier string) (string, error) {
	endpoint, err := ssooidc.NewDefaultEndpointResolverV2().ResolveEndpoint(ctx, ssooidc.EndpointParameters{
		Region: &s.region, UseDualStack: aws.Bool(false), UseFIPS: aws.Bool(false),
	})
	if err != nil {
		return "", err
	}
	challenge := sha256.Sum256([]byte(verifier))
	query := url.Values{
		"response_type":         {"code"},
		"client_id":             {clientID},
		"redirect_uri":          {redirect},
		"state":                 {nonce},
		"code_challenge_method": {"S256"},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(challenge[:])},
		"scopes":                {ssoScope},
	}
	return endpoint.URI.JoinPath("authorize").String() + "?" + query.Encode(), nil
}

var donePage = template.Must(template.New("done").Parse(`<!doctype html><meta charset="utf-8"><title>cloudCommander</title>
<body style="font: 16px system-ui; display: grid; place-content: center; height: 90vh; text-align: center; color-scheme: light dark">
<h1 style="font-size: 22px">{{.Title}}</h1><p>{{.Text}}</p>`))

// answer is what the browser comes back with.
type answer struct {
	code string
	err  error
}

// receive waits for the browser to come back with the authorization code.
func (t *tokens) receive(ctx context.Context, listener net.Listener, nonce string) (string, error) {
	answers := make(chan answer, 1)
	server := &http.Server{ReadHeaderTimeout: 10 * time.Second, Handler: t.callback(nonce, answers)}
	go func() { _ = server.Serve(listener) }()
	defer func() {
		// Let the browser receive the page before the server goes away.
		shutdown, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdown)
	}()
	select {
	case a := <-answers:
		return a.code, a.err
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

// callback handles the request that AWS sends the browser back with.
func (t *tokens) callback(nonce string, answers chan<- answer) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		// Any page in the browser can send requests here, only AWS knows the nonce.
		if r.URL.Path != redirectPath || subtle.ConstantTimeCompare([]byte(query.Get("state")), []byte(nonce)) != 1 {
			http.NotFound(w, r)
			return
		}
		a := answer{code: query.Get("code")}
		if a.code == "" {
			a.err = fmt.Errorf("sign in: %s", cmp.Or(query.Get("error_description"), query.Get("error"), "no code received"))
		}
		title, text := t.page(a.err == nil)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_ = donePage.Execute(w, struct{ Title, Text string }{title, text})
		select {
		case answers <- a:
		default: // the page was loaded again
		}
	}
}
