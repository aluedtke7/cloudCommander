package awsclient

import (
	"context"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
)

// SecretsManager has what the app uses of the Secrets Manager.
type SecretsManager struct {
	listSecrets          call[secretsmanager.ListSecretsInput, secretsmanager.ListSecretsOutput, secretsmanager.Options]
	describeSecret       call[secretsmanager.DescribeSecretInput, secretsmanager.DescribeSecretOutput, secretsmanager.Options]
	listSecretVersionIds call[secretsmanager.ListSecretVersionIdsInput, secretsmanager.ListSecretVersionIdsOutput, secretsmanager.Options]
	getSecretValue       call[secretsmanager.GetSecretValueInput, secretsmanager.GetSecretValueOutput, secretsmanager.Options]
	putSecretValue       call[secretsmanager.PutSecretValueInput, secretsmanager.PutSecretValueOutput, secretsmanager.Options]
	rotateSecret         call[secretsmanager.RotateSecretInput, secretsmanager.RotateSecretOutput, secretsmanager.Options]
	deleteSecret         call[secretsmanager.DeleteSecretInput, secretsmanager.DeleteSecretOutput, secretsmanager.Options]
	restoreSecret        call[secretsmanager.RestoreSecretInput, secretsmanager.RestoreSecretOutput, secretsmanager.Options]
}

// NewSecretsManager returns a client that gets its credentials from config.
func NewSecretsManager(config aws.Config) SecretsManager {
	client := secretsmanager.NewFromConfig(config)
	return SecretsManager{
		listSecrets:          client.ListSecrets,
		describeSecret:       client.DescribeSecret,
		listSecretVersionIds: client.ListSecretVersionIds,
		getSecretValue:       client.GetSecretValue,
		putSecretValue:       client.PutSecretValue,
		rotateSecret:         client.RotateSecret,
		deleteSecret:         client.DeleteSecret,
		restoreSecret:        client.RestoreSecret,
	}
}

func (c SecretsManager) ListSecrets(ctx context.Context, in *secretsmanager.ListSecretsInput, options ...func(*secretsmanager.Options)) (*secretsmanager.ListSecretsOutput, error) {
	return c.listSecrets(ctx, in, options...)
}

func (c SecretsManager) DescribeSecret(ctx context.Context, in *secretsmanager.DescribeSecretInput, options ...func(*secretsmanager.Options)) (*secretsmanager.DescribeSecretOutput, error) {
	return c.describeSecret(ctx, in, options...)
}

func (c SecretsManager) ListSecretVersionIds(ctx context.Context, in *secretsmanager.ListSecretVersionIdsInput, options ...func(*secretsmanager.Options)) (*secretsmanager.ListSecretVersionIdsOutput, error) {
	return c.listSecretVersionIds(ctx, in, options...)
}

func (c SecretsManager) GetSecretValue(ctx context.Context, in *secretsmanager.GetSecretValueInput, options ...func(*secretsmanager.Options)) (*secretsmanager.GetSecretValueOutput, error) {
	return c.getSecretValue(ctx, in, options...)
}

func (c SecretsManager) PutSecretValue(ctx context.Context, in *secretsmanager.PutSecretValueInput, options ...func(*secretsmanager.Options)) (*secretsmanager.PutSecretValueOutput, error) {
	return c.putSecretValue(ctx, in, options...)
}

func (c SecretsManager) RotateSecret(ctx context.Context, in *secretsmanager.RotateSecretInput, options ...func(*secretsmanager.Options)) (*secretsmanager.RotateSecretOutput, error) {
	return c.rotateSecret(ctx, in, options...)
}

func (c SecretsManager) DeleteSecret(ctx context.Context, in *secretsmanager.DeleteSecretInput, options ...func(*secretsmanager.Options)) (*secretsmanager.DeleteSecretOutput, error) {
	return c.deleteSecret(ctx, in, options...)
}

func (c SecretsManager) RestoreSecret(ctx context.Context, in *secretsmanager.RestoreSecretInput, options ...func(*secretsmanager.Options)) (*secretsmanager.RestoreSecretOutput, error) {
	return c.restoreSecret(ctx, in, options...)
}
