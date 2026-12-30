// Package secretsmanager shows and changes the secrets of the Secrets Manager. It
// asks for a value only if the user wants to see or change it.
package secretsmanager

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager/types"

	"github.com/aluedtke7/cloudCommander/internal/awsclient"
	"github.com/aluedtke7/cloudCommander/internal/jsonfile"
	"github.com/aluedtke7/cloudCommander/internal/uses"
)

type secretsAPI interface {
	ListSecrets(context.Context, *secretsmanager.ListSecretsInput, ...func(*secretsmanager.Options)) (*secretsmanager.ListSecretsOutput, error)
	DescribeSecret(context.Context, *secretsmanager.DescribeSecretInput, ...func(*secretsmanager.Options)) (*secretsmanager.DescribeSecretOutput, error)
	ListSecretVersionIds(context.Context, *secretsmanager.ListSecretVersionIdsInput, ...func(*secretsmanager.Options)) (*secretsmanager.ListSecretVersionIdsOutput, error)
	GetSecretValue(context.Context, *secretsmanager.GetSecretValueInput, ...func(*secretsmanager.Options)) (*secretsmanager.GetSecretValueOutput, error)
	PutSecretValue(context.Context, *secretsmanager.PutSecretValueInput, ...func(*secretsmanager.Options)) (*secretsmanager.PutSecretValueOutput, error)
	RotateSecret(context.Context, *secretsmanager.RotateSecretInput, ...func(*secretsmanager.Options)) (*secretsmanager.RotateSecretOutput, error)
	DeleteSecret(context.Context, *secretsmanager.DeleteSecretInput, ...func(*secretsmanager.Options)) (*secretsmanager.DeleteSecretOutput, error)
	RestoreSecret(context.Context, *secretsmanager.RestoreSecretInput, ...func(*secretsmanager.Options)) (*secretsmanager.RestoreSecretOutput, error)
}

// Service gives the frontend access to the Secrets Manager. Every method names
// the stage it works with.
type Service struct {
	client  func(stageID string) (secretsAPI, error)
	allow   Allow
	uses    *uses.Finder
	filters *jsonfile.Store[Filter]
}

// New returns a service that gets its credentials from config. It asks allow
// before it changes anything. The sources tell what uses the secrets of a stage.
// It remembers the filters in the file at filterPath and returns an error if it
// cannot read them, together with a usable service.
func New(config func(stageID string) (aws.Config, error), allow Allow, sources []uses.Source, filterPath string) (*Service, error) {
	return newService(func(stageID string) (secretsAPI, error) {
		cfg, err := config(stageID)
		if err != nil {
			return nil, err
		}
		return awsclient.NewSecretsManager(cfg), nil
	}, allow, sources, filterPath)
}

func newService(client func(string) (secretsAPI, error), allow Allow, sources []uses.Source, filterPath string) (*Service, error) {
	filters, err := jsonfile.OpenStore[Filter](filterPath)
	s := &Service{client: client, allow: allow, filters: filters}
	s.uses = uses.NewFinder(s.namesOf, sources)
	return s, err
}

// SecretName is a secret without anything else.
type SecretName struct {
	// ARN identifies the secret. AWS may take the end of a name for a part of an
	// ARN, so the app always asks with the whole ARN.
	ARN  string `json:"arn"`
	Name string `json:"name"`
}

// Secret is a secret without its value.
type Secret struct {
	SecretName
	Description string     `json:"description"`
	Created     *time.Time `json:"created"`
	Changed     *time.Time `json:"changed"`
	// Accessed is the day somebody has read the value. It is nil if nobody has.
	Accessed *time.Time `json:"accessed"`
	// Deleted is set if the secret is marked for deletion. AWS describes it once as
	// the time of the request, and once as the time when the secret goes away.
	Deleted  *time.Time `json:"deleted"`
	Rotation Rotation   `json:"rotation"`
	// Owner is the AWS service that manages the secret, such as "rds", if any.
	Owner string `json:"owner"`
	// PrimaryRegion is where the secret comes from. In other regions, it is a copy.
	// It is empty if there are no copies.
	PrimaryRegion string `json:"primaryRegion"`
	// KMSKey is empty if AWS manages the key.
	KMSKey string `json:"kmsKey"`
}

// Rotation says when and how a secret gets a new value.
type Rotation struct {
	Enabled bool `json:"enabled"`
	// Next is the latest time for the next rotation. If it has passed, the rotation
	// has failed or never began. AWS does not say more.
	Next *time.Time `json:"next"`
	Last *time.Time `json:"last"`
	// Function is the ARN of the Lambda function that does it, or empty if an AWS
	// service does. This and the schedule remain once the rotation is turned off.
	Function string `json:"function"`
	// Days is how many days are between rotations, if it is about days.
	Days *int64 `json:"days"`
	// Schedule is a cron() or rate() expression, in UTC, or empty.
	Schedule string `json:"schedule"`
	// Window is how long after its begin the rotation may happen, such as "3h".
	Window string `json:"window"`
}

func newRotation(enabled *bool, next, last *time.Time, function *string, rules *types.RotationRulesType) Rotation {
	r := Rotation{Enabled: aws.ToBool(enabled), Next: next, Last: last, Function: aws.ToString(function)}
	if rules != nil {
		r.Days, r.Schedule, r.Window = rules.AutomaticallyAfterDays, aws.ToString(rules.ScheduleExpression), aws.ToString(rules.Duration)
	}
	return r
}

func newSecret(s types.SecretListEntry) Secret {
	return Secret{
		SecretName: SecretName{ARN: aws.ToString(s.ARN), Name: aws.ToString(s.Name)}, Description: aws.ToString(s.Description),
		Created: s.CreatedDate, Changed: s.LastChangedDate, Accessed: s.LastAccessedDate, Deleted: s.DeletedDate,
		Rotation: newRotation(s.RotationEnabled, s.NextRotationDate, s.LastRotatedDate, s.RotationLambdaARN, s.RotationRules),
		Owner:    aws.ToString(s.OwningService), PrimaryRegion: aws.ToString(s.PrimaryRegion), KMSKey: aws.ToString(s.KmsKeyId),
	}
}

// Names lists the secrets of a stage by name, without those marked for deletion.
func (s *Service) Names(ctx context.Context, stageID string) ([]SecretName, error) {
	secrets, err := s.list(ctx, stageID, false)
	if err != nil {
		return nil, err
	}
	names := make([]SecretName, len(secrets))
	for i, secret := range secrets {
		names[i] = secret.SecretName
	}
	return names, nil
}

// Secrets lists the secrets of a stage by name, also those marked for deletion.
// Changes of the last five minutes may be missing, Details knows them.
func (s *Service) Secrets(ctx context.Context, stageID string) ([]Secret, error) {
	return s.list(ctx, stageID, true)
}

// pageSize is the most that AWS returns at once.
const pageSize = 100

func (s *Service) list(ctx context.Context, stageID string, deleted bool) ([]Secret, error) {
	client, err := s.client(stageID)
	if err != nil {
		return nil, err
	}
	found := []Secret{}
	pages := secretsmanager.NewListSecretsPaginator(client, &secretsmanager.ListSecretsInput{MaxResults: aws.Int32(pageSize), IncludePlannedDeletion: &deleted})
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return nil, err
		}
		for _, secret := range page.SecretList {
			found = append(found, newSecret(secret))
		}
	}
	slices.SortFunc(found, func(a, b Secret) int {
		return cmp.Or(strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), strings.Compare(a.ARN, b.ARN))
	})
	return found, nil
}
