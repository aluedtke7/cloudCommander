// Package signin gets AWS credentials for the stages. Every stage has its own,
// there is no current account.
package signin

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"strings"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/sts"

	"github.com/aluedtke7/cloudCommander/internal/stage"
)

const (
	checkInterval = time.Minute
	checkTimeout  = 30 * time.Second
)

// Secrets keeps credentials out of the settings files.
type Secrets interface {
	Get(key string, value any) (bool, error)
	Set(key string, value any) error
	Keep(keys []string) error
	Delete(key string) error
	// Retry asks for access again if it was denied before.
	Retry()
}

// State says whether a stage can be used.
type State string

const (
	StateChecking  State = "checking"
	StateSignedIn  State = "signedIn"
	StateSignedOut State = "signedOut" // the user has not signed in yet
	StateExpired   State = "expired"   // the user has to sign in again
	StateFailed    State = "failed"    // something else is wrong, see Error
)

// Step is what the user has to do to sign in.
type Step string

const (
	StepNone    Step = "none"
	StepBrowser Step = "browser"
	StepCode    Step = "code" // enter an MFA code
)

// Status is the sign-in state of a stage.
type Status struct {
	State State `json:"state"`
	Step  Step  `json:"step"`
	// Device is the serial number of the MFA device for StepCode. A user may have
	// several, and AWS only accepts codes of this one.
	Device string `json:"device"`
	// Identity is the ARN the stage works as.
	Identity string `json:"identity"`
	// Expires is when the user has to sign in again, nil if unknown.
	Expires *time.Time `json:"expires"`
	Error   string     `json:"error"`
}

// View is a stage with its sign-in state.
type View struct {
	Stage  stage.Stage `json:"stage"`
	Status Status      `json:"status"`
}

// Options configure a Service.
type Options struct {
	Stages  *stage.Store
	Secrets Secrets
	// OpenBrowser shows a web page in the user's browser.
	OpenBrowser func(url string) error
	// Page returns what the browser shows after a sign-in.
	Page func(success bool) (title, text string)
	// Changed is told about new stages and states.
	Changed func([]View)
	Log     *slog.Logger
}

// Service gives the frontend access to stages and sign-ins.
type Service struct {
	Options
	clients clients
	tokens  *tokens

	mu      sync.Mutex
	entries map[string]*entry // by stage ID

	notifying sync.Mutex // keeps the calls of Changed in order, guards last
	last      []View     // the views Changed has been told about
}

// entry is what the service knows about one version of a stage.
type entry struct {
	stage    stage.Stage
	checking sync.Mutex // one check at a time
	plan     *plan      // only used while checking
	status   Status     // guarded by Service.mu
	verified verification
	provider aws.CredentialsProvider // guarded by Service.mu, set while signed in
	portal   *portal                 // as provider, if there is one
}

// New returns a service that has not checked any stage yet.
func New(o Options) *Service { return newService(o, awsClients()) }

func newService(o Options, c clients) *Service {
	return &Service{
		Options: o, clients: c, entries: map[string]*entry{},
		tokens: &tokens{secrets: o.Secrets, clients: c, open: o.OpenBrowser, page: o.Page},
	}
}

// Run watches the sign-ins of all stages until ctx ends. If renew is true, it
// opens the browser once for every session that has expired.
//
//wails:ignore
func (s *Service) Run(ctx context.Context, renew bool) {
	s.checkAll(ctx)
	if renew {
		go s.renewExpired(ctx) // waits for the user
	}
	ticker := time.NewTicker(checkInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.checkAll(ctx)
		}
	}
}

func (s *Service) checkAll(ctx context.Context) {
	var wg sync.WaitGroup
	for _, st := range s.Stages.All() {
		wg.Go(func() { s.check(ctx, st, false) })
	}
	wg.Wait()
}

func (s *Service) renewExpired(ctx context.Context) {
	for _, view := range s.List() {
		if view.Status.State == StateExpired && view.Status.Step == StepBrowser {
			// Stages with the same session are signed in together, so look again.
			if e := s.entry(view.Stage); e != nil && s.statusOf(e).State == StateExpired {
				if err := s.SignIn(ctx, view.Stage.ID, ""); err != nil {
					s.Log.Warn("renew sign-in", "error", err)
				}
			}
		}
	}
}

// List returns all stages with their state.
func (s *Service) List() []View {
	views := []View{}
	for _, st := range s.Stages.All() {
		views = append(views, View{Stage: st, Status: s.statusOf(s.entry(st))})
	}
	return views
}

// SignedIn returns the IDs of the stages that are signed in, or that probably are
// because their check has not finished yet.
//
//wails:ignore
func (s *Service) SignedIn() []string {
	var ids []string
	for _, view := range s.List() {
		if view.Status.State == StateSignedIn || view.Status.State == StateChecking {
			ids = append(ids, view.Stage.ID)
		}
	}
	return ids
}

func (s *Service) statusOf(e *entry) Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	return e.status
}

// entry returns what is known about st. A changed sign-in starts over.
func (s *Service) entry(st stage.Stage) *entry {
	s.mu.Lock()
	defer s.mu.Unlock()
	e := s.entries[st.ID]
	if e == nil || e.stage.Login != st.Login || e.stage.Region != st.Region || e.stage.AccountID != st.AccountID {
		e = &entry{stage: st, status: Status{State: StateChecking, Step: StepNone}}
		s.entries[st.ID] = e
	}
	return e
}

func (s *Service) setStatus(e *entry, status Status) {
	s.mu.Lock()
	e.status, e.provider, e.portal = status, nil, nil
	if status.State == StateSignedIn {
		e.provider, e.portal = e.plan.provider, e.plan.portal
	}
	s.mu.Unlock()
	s.notify()
}

// notify tells the frontend about the views if they are new.
func (s *Service) notify() {
	s.notifying.Lock()
	defer s.notifying.Unlock()
	if views := s.List(); !reflect.DeepEqual(views, s.last) {
		s.last = views
		s.Changed(views)
	}
}

// check finds out whether the stage has valid credentials. With fresh, it does
// not rely on earlier results.
func (s *Service) check(ctx context.Context, st stage.Stage, fresh bool) {
	e := s.entry(st)
	e.checking.Lock()
	defer e.checking.Unlock()
	if ctx.Err() != nil {
		return
	}
	parent := ctx
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	before := s.statusOf(e)
	if e.plan == nil || fresh || before.State != StateSignedIn {
		// Profiles may have changed since the last try.
		p, err := s.planFor(ctx, st.ID, st.Login, st.AccountID, st.Region)
		if err != nil {
			s.setStatus(e, Status{State: StateFailed, Step: StepNone, Error: err.Error()})
			return
		}
		e.plan = &p
	}
	status := Status{Step: e.plan.step()}
	if e.plan.mfa != nil {
		status.Device = e.plan.mfa.serial
	}
	if before.State != StateSignedIn || fresh {
		e.verified.reset()
	}
	identity := ""
	c, err := e.plan.provider.Retrieve(ctx)
	if err == nil {
		identity, err = s.verify(ctx, e, c)
	}
	if parent.Err() != nil {
		return // the app quits
	}
	status.State = stateAfter(err)
	switch status.State {
	case StateSignedIn:
		status.Identity, status.Expires = identity, e.plan.expires()
	case StateFailed:
		status.Error = err.Error()
	}
	s.setStatus(e, status)
}

// stateAfter returns the state that the result of a check stands for.
func stateAfter(err error) State {
	switch {
	case err == nil:
		return StateSignedIn
	case errors.Is(err, errSignedOut):
		return StateSignedOut
	case errors.Is(err, errExpired):
		return StateExpired
	default:
		return StateFailed
	}
}

// ErrNotSignedIn is returned for a stage whose sign-in is missing or invalid.
var ErrNotSignedIn = errors.New("the stage is not signed in")

// Config returns what an AWS client needs to work with a stage. If the session
// ends while the client is in use, the state of the stage changes at once.
//
//wails:ignore
func (s *Service) Config(id string) (aws.Config, error) {
	st, err := s.Stages.Get(id)
	if err != nil {
		return aws.Config{}, err
	}
	e := s.entry(st)
	s.mu.Lock()
	provider := e.provider
	s.mu.Unlock()
	if provider == nil {
		return aws.Config{}, ErrNotSignedIn
	}
	return aws.Config{Region: st.Region, HTTPClient: httpClient, Credentials: aws.CredentialsProviderFunc(func(ctx context.Context) (aws.Credentials, error) {
		c, err := provider.Retrieve(ctx)
		if err == nil {
			_, err = s.verify(ctx, e, c)
		}
		if errors.Is(err, errSignedOut) || errors.Is(err, errExpired) || errors.Is(err, errWrongAccount) {
			go s.check(context.WithoutCancel(ctx), st, false)
		}
		if err != nil {
			return aws.Credentials{}, err
		}
		return c, nil
	})}, nil
}

// Allow reports whether a resource of a stage may be changed. Everything that
// changes something in AWS must ask here first, whatever the page has checked.
//
//wails:ignore
func (s *Service) Allow(id, resource, typed string) error {
	st, err := s.Stages.Get(id)
	if err != nil {
		return err
	}
	return st.Allow(resource, typed)
}

func (p *plan) step() Step {
	switch {
	case p.session != nil:
		return StepBrowser
	case p.mfa != nil:
		return StepCode
	default:
		return StepNone
	}
}

func (p *plan) expires() *time.Time {
	if p.mfa == nil {
		return nil
	}
	c, err := p.mfa.Retrieve(context.Background())
	if err != nil {
		return nil
	}
	return &c.Expires
}

var errWrongAccount = errors.New("wrong account")

// verification remembers which credentials belong to the account of a stage.
type verification struct {
	mu       sync.Mutex
	key      string // the access key ID
	identity string
}

func (v *verification) reset() {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.key = ""
}

// verify returns the identity behind credentials of a stage. They must belong
// to its account, which is what the user sees and confirms changes for. Renewed
// credentials are looked at again: a program that the profile names could return
// others.
func (s *Service) verify(ctx context.Context, e *entry, c aws.Credentials) (string, error) {
	e.verified.mu.Lock()
	defer e.verified.mu.Unlock()
	if e.verified.key == c.AccessKeyID && c.AccessKeyID != "" {
		return e.verified.identity, nil
	}
	account, identity, err := s.identity(ctx, e.stage.Region, credentials.StaticCredentialsProvider{Value: c})
	if err != nil {
		return "", err
	}
	if account != e.stage.AccountID {
		return "", accountError(account, e.stage.AccountID)
	}
	e.verified.key, e.verified.identity = c.AccessKeyID, identity
	return identity, nil
}

func accountError(got, want string) error {
	return fmt.Errorf("%w: the credentials belong to account %s, not to %s", errWrongAccount, got, want)
}

func (s *Service) identity(ctx context.Context, region string, provider aws.CredentialsProvider) (account, identity string, err error) {
	out, err := s.clients.sts(region, provider).GetCallerIdentity(ctx, &sts.GetCallerIdentityInput{})
	if err != nil {
		return "", "", err
	}
	return aws.ToString(out.Account), aws.ToString(out.Arn), nil
}

// SignIn signs in to the session a stage uses. Other stages with the same
// session benefit too. The code is only needed for StepCode.
func (s *Service) SignIn(ctx context.Context, id, code string) error {
	s.Secrets.Retry()
	st, err := s.Stages.Get(id)
	if err != nil {
		return err
	}
	if e := s.entry(st); s.statusOf(e).State == StateFailed {
		// The sign-in may be fine, for example if the network was down.
		s.check(ctx, st, true)
		if s.statusOf(e).State == StateSignedIn {
			return nil
		}
	}
	p, err := s.planFor(ctx, st.ID, st.Login, st.AccountID, st.Region)
	if err != nil {
		return err
	}
	if err := s.signIn(ctx, p, code); err != nil {
		return err
	}
	// The page that waits for this may be gone once the stage is signed in.
	s.checkAfterSignIn(context.WithoutCancel(ctx), st)
	return nil
}

func (s *Service) signIn(ctx context.Context, p plan, code string) error {
	if p.session != nil {
		if err := s.tokens.signIn(ctx, *p.session); err != nil {
			return err
		}
	}
	if p.mfa != nil {
		return p.mfa.signIn(ctx, strings.TrimSpace(code))
	}
	return nil
}

// checkAfterSignIn checks st again, and every stage that waits for a sign-in.
func (s *Service) checkAfterSignIn(ctx context.Context, st stage.Stage) {
	var wg sync.WaitGroup
	for _, other := range s.Stages.All() {
		if other.ID == st.ID || s.statusOf(s.entry(other)).State != StateSignedIn {
			wg.Go(func() { s.check(ctx, other, true) })
		}
	}
	wg.Wait()
}

// Add signs in as described by st and stores it. The secret is the secret
// access key for stage.MethodKey, the code is an MFA code.
func (s *Service) Add(ctx context.Context, st stage.Stage, secret, code string) (stage.Stage, error) {
	s.Secrets.Retry()
	st.ID = stage.NewID()
	if err := st.Validate(); err != nil {
		return stage.Stage{}, err
	}
	if st.Login.Method == stage.MethodKey {
		if err := s.Secrets.Set(keySecret(st.ID), strings.TrimSpace(secret)); err != nil {
			return stage.Stage{}, err
		}
	}
	added, err := s.add(ctx, st, code)
	if err != nil {
		if st.Login.Method == stage.MethodKey {
			err = errors.Join(err, s.Secrets.Delete(keySecret(st.ID)))
		}
		return stage.Stage{}, err
	}
	s.check(context.WithoutCancel(ctx), added, true)
	return added, nil
}

func (s *Service) add(ctx context.Context, st stage.Stage, code string) (stage.Stage, error) {
	p, err := s.planFor(ctx, st.ID, st.Login, st.AccountID, st.Region)
	if err != nil {
		return stage.Stage{}, err
	}
	// Sign in only if there is no session yet, a stage may share it.
	if _, err := p.provider.Retrieve(ctx); errors.Is(err, errSignedOut) || errors.Is(err, errExpired) {
		if err := s.signIn(ctx, p, code); err != nil {
			return stage.Stage{}, err
		}
	}
	account, _, err := s.identity(ctx, st.Region, p.provider)
	if err != nil {
		return stage.Stage{}, err
	}
	if st.AccountID != "" && st.AccountID != account {
		return stage.Stage{}, accountError(account, st.AccountID)
	}
	st.AccountID = account
	return s.Stages.Put(st)
}

// Save changes a stage. The way it signs in and its account stay the same,
// except for the role in IAM Identity Center.
func (s *Service) Save(ctx context.Context, st stage.Stage) error {
	old, err := s.Stages.Get(st.ID)
	if err != nil {
		return err
	}
	login := old.Login
	login.RoleName = st.Login.RoleName
	if st.Login != login || st.AccountID != old.AccountID {
		return errors.New("the sign-in and the account of a stage cannot change")
	}
	if st, err = s.Stages.Put(st); err != nil {
		return err
	}
	s.notify()
	if s.statusOf(s.entry(st)).State == StateChecking {
		go s.check(context.WithoutCancel(ctx), st, true)
	}
	return nil
}

// Remove deletes a stage and all secrets that no other stage needs.
func (s *Service) Remove(ctx context.Context, id string) error {
	st, err := s.Stages.Get(id)
	if err != nil {
		return err
	}
	if st.Login.Method == stage.MethodKey {
		// prune gives up if it cannot tell what other stages need. The access key
		// belongs to this one alone, so it must go in any case. It goes first: if
		// that fails, the stage stays, and the user can try again.
		s.Secrets.Retry()
		if err := s.Secrets.Delete(keySecret(id)); err != nil {
			return err
		}
	}
	if err := s.Stages.Remove(id); err != nil {
		return err
	}
	s.mu.Lock()
	delete(s.entries, id)
	s.mu.Unlock()
	s.notify()
	s.prune(ctx)
	return nil
}

// prune deletes the secrets that no stage needs.
func (s *Service) prune(ctx context.Context) {
	var keys []string
	for _, st := range s.Stages.All() {
		p, err := s.planFor(ctx, st.ID, st.Login, st.AccountID, st.Region)
		if err != nil {
			// Without its profile, nobody knows which secrets this stage needs.
			s.Log.Warn("keep all secrets", "stage", st.ID, "error", err)
			return
		}
		keys = append(keys, keySecret(st.ID))
		if p.session != nil {
			keys = append(keys, p.session.key())
		}
		if p.mfa != nil {
			keys = append(keys, p.mfa.key)
		}
	}
	if err := s.Secrets.Keep(keys); err != nil {
		s.Log.Error("delete unused secrets", "error", err)
	}
}
