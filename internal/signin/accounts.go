package signin

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/sso"
)

// Account is an AWS account the user has access to.
type Account struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// SignInSession signs in to an IAM Identity Center before there is a stage.
func (s *Service) SignInSession(ctx context.Context, startURL, region string) error {
	s.Secrets.Retry()
	return s.tokens.signIn(ctx, session{strings.TrimSpace(startURL), region})
}

// Accounts lists the accounts of a session. It returns nil without a sign-in.
func (s *Service) Accounts(ctx context.Context, startURL, region string) ([]Account, error) {
	accounts := []Account{}
	err := s.withToken(ctx, session{strings.TrimSpace(startURL), region}, func(client ssoAPI, token string) error {
		input := &sso.ListAccountsInput{AccessToken: &token, MaxResults: aws.Int32(100)}
		for {
			out, err := client.ListAccounts(ctx, input)
			if err != nil {
				return err
			}
			for _, a := range out.AccountList {
				accounts = append(accounts, Account{ID: aws.ToString(a.AccountId), Name: aws.ToString(a.AccountName)})
			}
			if aws.ToString(out.NextToken) == "" {
				return nil
			}
			input.NextToken = out.NextToken
		}
	})
	if errors.Is(err, errSignedOut) || errors.Is(err, errExpired) {
		return nil, nil
	}
	slices.SortFunc(accounts, func(a, b Account) int {
		return cmp.Or(cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), cmp.Compare(a.ID, b.ID))
	})
	return accounts, err
}

// Roles lists the roles the user may use in an account.
func (s *Service) Roles(ctx context.Context, startURL, region, account string) ([]string, error) {
	roles := []string{}
	err := s.withToken(ctx, session{strings.TrimSpace(startURL), region}, func(client ssoAPI, token string) error {
		input := &sso.ListAccountRolesInput{AccessToken: &token, AccountId: &account, MaxResults: aws.Int32(100)}
		for {
			out, err := client.ListAccountRoles(ctx, input)
			if err != nil {
				return err
			}
			for _, r := range out.RoleList {
				roles = append(roles, aws.ToString(r.RoleName))
			}
			if aws.ToString(out.NextToken) == "" {
				return nil
			}
			input.NextToken = out.NextToken
		}
	})
	slices.Sort(roles)
	return roles, err
}

func (s *Service) withToken(ctx context.Context, session session, do func(ssoAPI, string) error) error {
	token, err := s.tokens.token(ctx, session)
	if err != nil {
		return err
	}
	err = do(s.clients.sso(session.region), token)
	if unauthorized(err) {
		return s.tokens.end(session, token)
	}
	return err
}
