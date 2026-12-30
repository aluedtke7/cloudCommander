package signin

import (
	"context"
	"net/http"

	"github.com/aws/aws-sdk-go-v2/aws"
	awshttp "github.com/aws/aws-sdk-go-v2/aws/transport/http"
	"github.com/aws/aws-sdk-go-v2/service/sso"
	"github.com/aws/aws-sdk-go-v2/service/ssooidc"
	"github.com/aws/aws-sdk-go-v2/service/sts"
)

type oidcAPI interface {
	RegisterClient(context.Context, *ssooidc.RegisterClientInput, ...func(*ssooidc.Options)) (*ssooidc.RegisterClientOutput, error)
	CreateToken(context.Context, *ssooidc.CreateTokenInput, ...func(*ssooidc.Options)) (*ssooidc.CreateTokenOutput, error)
}

type ssoAPI interface {
	GetRoleCredentials(context.Context, *sso.GetRoleCredentialsInput, ...func(*sso.Options)) (*sso.GetRoleCredentialsOutput, error)
	ListAccounts(context.Context, *sso.ListAccountsInput, ...func(*sso.Options)) (*sso.ListAccountsOutput, error)
	ListAccountRoles(context.Context, *sso.ListAccountRolesInput, ...func(*sso.Options)) (*sso.ListAccountRolesOutput, error)
}

type stsAPI interface {
	GetCallerIdentity(context.Context, *sts.GetCallerIdentityInput, ...func(*sts.Options)) (*sts.GetCallerIdentityOutput, error)
	GetSessionToken(context.Context, *sts.GetSessionTokenInput, ...func(*sts.Options)) (*sts.GetSessionTokenOutput, error)
	GetFederationToken(context.Context, *sts.GetFederationTokenInput, ...func(*sts.Options)) (*sts.GetFederationTokenOutput, error)
	AssumeRole(context.Context, *sts.AssumeRoleInput, ...func(*sts.Options)) (*sts.AssumeRoleOutput, error)
}

// httpClient keeps one pool of connections for all AWS clients. A client that
// gets none, or one of the SDK's own type, would create a pool of its own.
var httpClient = &http.Client{Transport: awshttp.NewBuildableClient().GetTransport()}

// clients creates the AWS clients. Tests replace it.
type clients struct {
	oidc func(region string) oidcAPI
	sso  func(region string) ssoAPI
	sts  func(region string, credentials aws.CredentialsProvider) stsAPI
	// web is for addresses of AWS that the SDK does not know.
	web *http.Client
}

func awsClients() clients {
	return clients{
		oidc: func(region string) oidcAPI {
			return ssooidc.New(ssooidc.Options{Region: region, HTTPClient: httpClient})
		},
		sso: func(region string) ssoAPI { return sso.New(sso.Options{Region: region, HTTPClient: httpClient}) },
		sts: func(region string, credentials aws.CredentialsProvider) stsAPI {
			return sts.New(sts.Options{Region: region, HTTPClient: httpClient, Credentials: credentials})
		},
		web: httpClient,
	}
}
