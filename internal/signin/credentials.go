package signin

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/aws/retry"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/credentials/stscreds"
	"github.com/aws/aws-sdk-go-v2/service/sso"
	ssotypes "github.com/aws/aws-sdk-go-v2/service/sso/types"
	"github.com/aws/aws-sdk-go-v2/service/sts"

	"github.com/aluedtke7/cloudCommander/internal/stage"
)

var (
	errSignedOut = errors.New("not signed in")
	errExpired   = errors.New("the session has expired")
	// The frontend knows this text and explains it.
	errCodeRejected = errors.New("AWS rejected the MFA code")
)

// codeRejected is how AWS words that a code is wrong or was used before.
const codeRejected = "invalid MFA one time pass code"

// mfaDuration is how long a sign-in with an MFA code lasts.
const mfaDuration = 12 * time.Hour

// maxRoleDuration is what AWS allows if a role is assumed with temporary
// credentials. The app renews them anyway, so it never needs more.
const maxRoleDuration = time.Hour

// plan says how a stage gets its credentials and what the user has to do for it.
type plan struct {
	provider aws.CredentialsProvider
	session  *session // needs a sign-in with the browser
	mfa      *mfa     // needs a code
	portal   *portal  // where the user finds the same role in the browser
}

func keySecret(id string) string { return "key|" + id }

// planFor resolves login. It only reads local files.
func (s *Service) planFor(ctx context.Context, id string, login stage.Login, account, region string) (plan, error) {
	switch login.Method {
	case stage.MethodSSO:
		return s.ssoPlan(session{login.StartURL, login.SSORegion}, account, login.RoleName), nil
	case stage.MethodProfile:
		profile, err := loadProfile(ctx, login.Profile)
		if err != nil {
			return plan{}, err
		}
		return s.profilePlan(ctx, &profile, region)
	case stage.MethodRole:
		profile, err := loadProfile(ctx, login.Profile)
		if err != nil {
			return plan{}, err
		}
		base, err := s.profilePlan(ctx, &profile, region)
		if err != nil {
			return plan{}, err
		}
		return s.rolePlan(base, login.MFASerial, login.RoleARN, region, nil), nil
	case stage.MethodKey:
		return plan{provider: aws.CredentialsProviderFunc(func(ctx context.Context) (aws.Credentials, error) {
			var secret string
			found, err := s.Secrets.Get(keySecret(id), &secret)
			if err != nil {
				return aws.Credentials{}, err
			}
			if !found {
				return aws.Credentials{}, errors.New("the secret access key is not in the keychain")
			}
			return credentials.NewStaticCredentialsProvider(login.AccessKeyID, secret, "").Retrieve(ctx)
		})}, nil
	default:
		return plan{}, login.Validate()
	}
}

func (s *Service) ssoPlan(session session, account, role string) plan {
	return plan{
		provider: aws.NewCredentialsCache(ssoRole{s.tokens, session, account, role}, early),
		session:  &session,
		portal:   &portal{session.startURL, account, role},
	}
}

// profilePlan uses the app's own sign-in for IAM Identity Center and MFA codes,
// and leaves everything else to the AWS SDK.
func (s *Service) profilePlan(ctx context.Context, p *config.SharedConfig, region string) (plan, error) {
	switch {
	case p.RoleARN != "" && p.Source != nil:
		base, err := s.profilePlan(ctx, p.Source, region)
		if err != nil {
			return plan{}, err
		}
		return s.rolePlan(base, p.MFASerial, p.RoleARN, region, func(o *stscreds.AssumeRoleOptions) {
			if p.ExternalID != "" {
				o.ExternalID = &p.ExternalID
			}
			if p.RoleSessionName != "" {
				o.RoleSessionName = p.RoleSessionName
			}
			if p.RoleDurationSeconds != nil {
				o.Duration = min(*p.RoleDurationSeconds, maxRoleDuration)
			}
		}), nil
	case p.SSOSession != nil && p.SSOAccountID != "":
		return s.ssoPlan(session{p.SSOSession.SSOStartURL, p.SSOSession.SSORegion}, p.SSOAccountID, p.SSORoleName), nil
	case p.SSOStartURL != "":
		return s.ssoPlan(session{p.SSOStartURL, p.SSORegion}, p.SSOAccountID, p.SSORoleName), nil
	}
	configFiles, credentialsFiles := profileFiles()
	cfg, err := config.LoadDefaultConfig(ctx, config.WithSharedConfigProfile(p.Profile), config.WithRegion(region),
		config.WithSharedConfigFiles(configFiles), config.WithSharedCredentialsFiles(credentialsFiles))
	if err != nil {
		return plan{}, err
	}
	return plan{provider: cfg.Credentials}, nil
}

func (s *Service) rolePlan(base plan, mfaSerial, role, region string, options func(*stscreds.AssumeRoleOptions)) plan {
	if mfaSerial != "" {
		base.mfa = &mfa{service: s, key: "mfa|" + mfaSerial, serial: mfaSerial, region: region, base: base.provider}
		base.provider = base.mfa
	}
	base.portal = nil // it only knows the role before
	base.provider = aws.NewCredentialsCache(
		stscreds.NewAssumeRoleProvider(s.clients.sts(region, base.provider), role, func(o *stscreds.AssumeRoleOptions) {
			o.RoleSessionName = "cloudCommander"
			if options != nil {
				options(o)
			}
		}), early)
	return base
}

func early(o *aws.CredentialsCacheOptions) { o.ExpiryWindow = expiryMargin }

// ssoRole gets credentials for a role from IAM Identity Center.
type ssoRole struct {
	tokens        *tokens
	session       session
	account, role string
}

func (r ssoRole) Retrieve(ctx context.Context) (aws.Credentials, error) {
	token, err := r.tokens.token(ctx, r.session)
	if err != nil {
		return aws.Credentials{}, err
	}
	out, err := r.tokens.clients.sso(r.session.region).GetRoleCredentials(ctx, &sso.GetRoleCredentialsInput{
		AccessToken: &token, AccountId: &r.account, RoleName: &r.role,
	})
	if unauthorized(err) {
		return aws.Credentials{}, r.tokens.end(r.session, token)
	}
	if err != nil {
		return aws.Credentials{}, fmt.Errorf("get credentials for role %s: %w", r.role, err)
	}
	c := out.RoleCredentials
	return aws.Credentials{
		AccessKeyID:     aws.ToString(c.AccessKeyId),
		SecretAccessKey: aws.ToString(c.SecretAccessKey),
		SessionToken:    aws.ToString(c.SessionToken),
		AccountID:       r.account,
		CanExpire:       true,
		Expires:         time.UnixMilli(c.Expiration),
	}, nil
}

func unauthorized(err error) bool {
	var u *ssotypes.UnauthorizedException
	return errors.As(err, &u)
}

// mfa is a temporary session that was confirmed with an MFA code. Roles can be
// assumed with it without asking for another code. A device belongs to a single
// user, so all profiles with the same device share the session.
type mfa struct {
	service     *Service
	key, serial string
	region      string
	base        aws.CredentialsProvider
}

type mfaState struct {
	AccessKeyID     string    `json:"accessKeyId"`
	SecretAccessKey string    `json:"secretAccessKey"`
	SessionToken    string    `json:"sessionToken"`
	Expires         time.Time `json:"expires"`
}

func (m *mfa) Retrieve(context.Context) (aws.Credentials, error) {
	var state mfaState
	found, err := m.service.Secrets.Get(m.key, &state)
	switch {
	case err != nil:
		return aws.Credentials{}, err
	case !found:
		return aws.Credentials{}, errSignedOut
	case time.Until(state.Expires) <= expiryMargin:
		return aws.Credentials{}, errExpired
	}
	return aws.Credentials{
		AccessKeyID: state.AccessKeyID, SecretAccessKey: state.SecretAccessKey, SessionToken: state.SessionToken,
		CanExpire: true, Expires: state.Expires,
	}, nil
}

func (m *mfa) signIn(ctx context.Context, code string) error {
	out, err := m.service.clients.sts(m.region, m.base).GetSessionToken(ctx, &sts.GetSessionTokenInput{
		DurationSeconds: aws.Int32(int32(mfaDuration.Seconds())), SerialNumber: &m.serial, TokenCode: &code,
	}, func(o *sts.Options) {
		// AWS accepts a code only once, so a second attempt would fail and hide the
		// first error. It makes sense only if the clock is wrong: then AWS has
		// not looked at the code, and the SDK corrects the time.
		o.Retryer = retry.NewStandard(func(o *retry.StandardOptions) {
			o.Retryables = []retry.IsErrorRetryable{retry.RetryableError{}}
		})
	})
	if err != nil && strings.Contains(err.Error(), codeRejected) {
		return fmt.Errorf("%w: %w", errCodeRejected, err)
	}
	if err != nil {
		return fmt.Errorf("sign in with MFA: %w", err)
	}
	c := out.Credentials
	return m.service.Secrets.Set(m.key, mfaState{
		AccessKeyID: aws.ToString(c.AccessKeyId), SecretAccessKey: aws.ToString(c.SecretAccessKey),
		SessionToken: aws.ToString(c.SessionToken), Expires: aws.ToTime(c.Expiration),
	})
}

// profileFiles returns the AWS configuration files, which the user may have
// moved.
func profileFiles() (configFiles, credentialsFiles []string) {
	configFiles, credentialsFiles = config.DefaultSharedConfigFiles, config.DefaultSharedCredentialsFiles
	if path := os.Getenv("AWS_CONFIG_FILE"); path != "" {
		configFiles = []string{path}
	}
	if path := os.Getenv("AWS_SHARED_CREDENTIALS_FILE"); path != "" {
		credentialsFiles = []string{path}
	}
	return configFiles, credentialsFiles
}

func loadProfile(ctx context.Context, name string) (config.SharedConfig, error) {
	configFiles, credentialsFiles := profileFiles()
	return config.LoadSharedConfigProfile(ctx, name, func(o *config.LoadSharedConfigOptions) {
		o.ConfigFiles, o.CredentialsFiles = configFiles, credentialsFiles
	})
}
