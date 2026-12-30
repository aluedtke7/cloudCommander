package secretsmanager

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
)

// Allow reports whether a secret of a stage may be changed. typed is what the
// user has typed to confirm it.
type Allow func(stageID, resource, typed string) error

// The days that AWS lets a secret be restored after its deletion.
const (
	minRecoveryDays = 7
	maxRecoveryDays = 30
)

var errChanged = errors.New("somebody has changed the secret in the meantime")

// changing returns the client for a change, if the stage allows it, and what the
// secret is like now. As with all changes, typed is what the user has typed to
// confirm it: the name of the secret. AWS says what that is, not the caller.
func (s *Service) changing(ctx context.Context, stageID, arn, typed string) (secretsAPI, *secretsmanager.DescribeSecretOutput, error) {
	client, err := s.client(stageID)
	if err != nil {
		return nil, nil, err
	}
	current, err := client.DescribeSecret(ctx, &secretsmanager.DescribeSecretInput{SecretId: &arn})
	if err != nil {
		return nil, nil, err
	}
	if err := s.allow(stageID, aws.ToString(current.Name), typed); err != nil {
		return nil, nil, err
	}
	return client, current, nil
}

// SetValue gives a secret a new text, which makes a new version. seen is the ID
// of the version the user has looked at, or empty if there was none. It fails if
// another one is the current one now, so that nobody's change gets lost unnoticed.
func (s *Service) SetValue(ctx context.Context, stageID, arn, typed, seen, value string) error {
	client, current, err := s.changing(ctx, stageID, arn, typed)
	if err != nil {
		return err
	}
	if currentVersion(current) != seen {
		return errChanged
	}
	_, err = client.PutSecretValue(ctx, &secretsmanager.PutSecretValueInput{SecretId: &arn, SecretString: &value}, once)
	return err
}

func currentVersion(secret *secretsmanager.DescribeSecretOutput) string {
	for id, stages := range secret.VersionIdsToStages {
		if slices.Contains(stages, StageCurrent) {
			return id
		}
	}
	return ""
}

// Rotate starts a rotation as it is set up for the secret. It goes on in the
// background, and AWS does not tell if it fails.
func (s *Service) Rotate(ctx context.Context, stageID, arn, typed string) error {
	client, _, err := s.changing(ctx, stageID, arn, typed)
	if err != nil {
		return err
	}
	_, err = client.RotateSecret(ctx, &secretsmanager.RotateSecretInput{SecretId: &arn}, once)
	return err
}

// Delete marks a secret for deletion. Nobody can read it from now on, but it can
// be restored for some days.
func (s *Service) Delete(ctx context.Context, stageID, arn, typed string, days int64) error {
	if days < minRecoveryDays || days > maxRecoveryDays {
		return fmt.Errorf("a secret must be recoverable for %d to %d days, not %d", minRecoveryDays, maxRecoveryDays, days)
	}
	client, _, err := s.changing(ctx, stageID, arn, typed)
	if err != nil {
		return err
	}
	_, err = client.DeleteSecret(ctx, &secretsmanager.DeleteSecretInput{SecretId: &arn, RecoveryWindowInDays: &days}, once)
	return err
}

// Restore takes back that a secret is marked for deletion.
func (s *Service) Restore(ctx context.Context, stageID, arn, typed string) error {
	client, _, err := s.changing(ctx, stageID, arn, typed)
	if err != nil {
		return err
	}
	_, err = client.RestoreSecret(ctx, &secretsmanager.RestoreSecretInput{SecretId: &arn}, once)
	return err
}

// once stops the SDK from repeating a request whose answer got lost. The user
// decides whether to try again.
func once(o *secretsmanager.Options) { o.Retryer = aws.NopRetryer{} }
