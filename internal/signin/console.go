package signin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/sts"
)

var (
	errNoConsole    = errors.New("this is no address of the AWS console")
	errNoUserLink   = errors.New("the browser could not be signed in as the user of this stage")
	errNoLoginToken = errors.New("AWS did not return a link to sign in to the console")
)

// consoleHosts are the ends of the hosts that the AWS console has in the
// partitions of AWS.
var consoleHosts = []string{".console.aws.amazon.com", ".console.amazonaws.cn", ".console.amazonaws-us-gov.com"}

// consoleTimeout is how long the user waits at most until the browser opens.
const consoleTimeout = 20 * time.Second

// consoleSession is how long the user can work in the console at least, unless the
// credentials never last that long.
const consoleSession = 45 * time.Minute

// portal is where the user has a role in the access portal of IAM Identity
// Center.
type portal struct{ startURL, account, role string }

// OpenConsole opens a page of the AWS console in the browser, in the account of a
// stage and with its role or user. If AWS refuses that for a user, the page still
// opens, in an account that the browser is signed in to, and the error says why.
// The address goes from here to the browser only, as it may let everybody sign in
// who gets it in time.
func (s *Service) OpenConsole(ctx context.Context, stageID, page string) error {
	if !isConsole(page) {
		return errNoConsole
	}
	ctx, cancel := context.WithTimeout(ctx, consoleTimeout)
	defer cancel()
	address, err := s.consoleAddress(ctx, stageID, page)
	if errors.Is(err, errNoUserLink) && ctx.Err() == nil {
		return errors.Join(err, s.OpenBrowser(page))
	}
	if err != nil {
		return err
	}
	return s.OpenBrowser(address)
}

func isConsole(address string) bool {
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return false
	}
	for _, end := range consoleHosts {
		if strings.HasSuffix("."+u.Hostname(), end) {
			return true
		}
	}
	return false
}

func (s *Service) consoleAddress(ctx context.Context, stageID, page string) (string, error) {
	st, err := s.Stages.Get(stageID)
	if err != nil {
		return "", err
	}
	e := s.entry(st)
	s.mu.Lock()
	p, provider := e.portal, e.provider
	s.mu.Unlock()
	if p != nil {
		if address, ok := p.link(page); ok {
			return address, nil
		}
	}
	config, err := s.Config(stageID)
	if err != nil {
		return "", err
	}
	c, err := config.Credentials.Retrieve(ctx)
	if err != nil {
		return "", err
	}
	identity, err := s.verify(ctx, e, c)
	if err != nil {
		return "", err
	}
	if !strings.Contains(identity, ":assumed-role/") {
		// AWS makes links only for temporary credentials.
		if c, err = s.federate(ctx, st.Region, c, identity); err != nil {
			return "", fmt.Errorf("%w: %w", errNoUserLink, err)
		}
		return s.loginLink(ctx, st.Region, c, page)
	}
	// The console lasts only as long as the credentials, and these may have been in
	// use for a while.
	if cache, ok := provider.(*aws.CredentialsCache); ok && c.CanExpire && time.Until(c.Expires) < consoleSession {
		cache.Invalidate()
		if c, err = config.Credentials.Retrieve(ctx); err != nil {
			return "", err
		}
	}
	return s.loginLink(ctx, st.Region, c, page)
}

// userSession is how long the browser stays signed in as a user.
const userSession = time.Hour

// allowAll is a session policy that takes nothing away from the permissions of the
// user. It cannot add any either, but without a policy, nothing would be allowed.
const allowAll = `{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Action":"*","Resource":"*"}]}`

// The name of a federated user has from 2 to 32 characters.
const (
	leastName = 2
	mostName  = 32
)

// federate returns temporary credentials for a user with a permanent access key.
func (s *Service) federate(ctx context.Context, region string, c aws.Credentials, identity string) (aws.Credentials, error) {
	// The name of a user is a valid one here too, and tells in CloudTrail who it was.
	name := identity[strings.LastIndexAny(identity, "/:")+1:]
	if len(name) < leastName {
		name = "cloudCommander"
	}
	out, err := s.clients.sts(region, credentials.StaticCredentialsProvider{Value: c}).GetFederationToken(ctx, &sts.GetFederationTokenInput{
		Name: aws.String(name[:min(len(name), mostName)]), Policy: aws.String(allowAll), DurationSeconds: aws.Int32(int32(userSession.Seconds())),
	})
	if err != nil {
		return aws.Credentials{}, err
	}
	f := out.Credentials
	return aws.Credentials{AccessKeyID: aws.ToString(f.AccessKeyId), SecretAccessKey: aws.ToString(f.SecretAccessKey), SessionToken: aws.ToString(f.SessionToken)}, nil
}

// link returns an address that signs in to the role and shows a page. The portal
// has these only under its own hosts, and not under the issuer URL that AWS also
// offers for signing in. See
// https://docs.aws.amazon.com/singlesignon/latest/userguide/createshortcutlink.html
func (p portal) link(page string) (string, bool) {
	base, _, _ := strings.Cut(p.startURL, "#")
	base = strings.TrimSuffix(base, "/")
	u, err := url.Parse(base)
	if err != nil || !strings.HasSuffix(u.Hostname(), ".awsapps.com") && !strings.HasSuffix(u.Hostname(), ".app.aws") {
		return "", false
	}
	return fmt.Sprintf("%s/#/console?account_id=%s&role_name=%s&destination=%s", base, component(p.account), component(p.role), component(page)), true
}

// component encodes a value for the part of an address behind the #, where a
// plus sign is no space.
func component(value string) string {
	return strings.ReplaceAll(url.QueryEscape(value), "+", "%20")
}

// loginLink asks AWS for an address that signs in with temporary credentials and
// shows a page. It is valid for 15 minutes, and the console for as long as
// the credentials. See
// https://docs.aws.amazon.com/IAM/latest/UserGuide/id_roles_providers_enable-console-custom-url.html
func (s *Service) loginLink(ctx context.Context, region string, c aws.Credentials, page string) (string, error) {
	session, err := json.Marshal(map[string]string{"sessionId": c.AccessKeyID, "sessionKey": c.SecretAccessKey, "sessionToken": c.SessionToken})
	if err != nil {
		return "", err
	}
	endpoint := federationEndpoint(region)
	token, err := s.loginToken(ctx, endpoint+"?"+url.Values{"Action": {"getSigninToken"}, "Session": {string(session)}}.Encode())
	if err != nil {
		return "", err
	}
	return endpoint + "?" + url.Values{
		"Action": {"login"}, "Issuer": {"https://github.com/aluedtke7/cloudCommander"}, "Destination": {page}, "SigninToken": {token},
	}.Encode(), nil
}

func federationEndpoint(region string) string {
	switch {
	case strings.HasPrefix(region, "cn-"):
		return "https://signin.amazonaws.cn/federation"
	case strings.HasPrefix(region, "us-gov-"):
		return "https://signin.amazonaws-us-gov.com/federation"
	default:
		return "https://signin.aws.amazon.com/federation"
	}
}

// loginToken gets a token from an address with credentials in it. No error may
// contain that address.
func (s *Service) loginToken(ctx context.Context, address string) (string, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return "", errNoLoginToken
	}
	client := *s.clients.web
	// Go would tell the next host where it comes from, with the credentials.
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	response, err := client.Do(request)
	if err != nil {
		var u *url.Error
		if errors.As(err, &u) {
			err = u.Err // without the address
		}
		return "", fmt.Errorf("%w: %w", errNoLoginToken, err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%w: %s", errNoLoginToken, response.Status)
	}
	var answer struct{ SigninToken string }
	if err := json.NewDecoder(response.Body).Decode(&answer); err != nil || answer.SigninToken == "" {
		return "", errNoLoginToken
	}
	return answer.SigninToken, nil
}
