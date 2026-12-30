package parameters

import (
	"context"
	"errors"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	"github.com/aws/aws-sdk-go-v2/service/ssm/types"
)

// Allow reports whether a parameter of a stage may be changed. typed is what the
// user has typed to confirm it.
type Allow func(stageID, resource, typed string) error

var errChanged = errors.New("somebody has changed the parameter in the meantime")

// changing returns the client for a change, if the stage allows it. As with all
// changes, typed is what the user has typed to confirm it: the full name.
func (s *Service) changing(stageID, name, typed string) (ssmAPI, error) {
	client, err := s.client(stageID)
	if err != nil {
		return nil, err
	}
	if err := s.allow(stageID, name, typed); err != nil {
		return nil, err
	}
	return client, nil
}

// SetValue gives a parameter a new value, which makes a new version. seen is the
// version the user has looked at. It fails if there is a newer one, so that
// nobody's change gets lost unnoticed.
func (s *Service) SetValue(ctx context.Context, stageID, name, typed string, seen int64, value string) error {
	client, err := s.changing(stageID, name, typed)
	if err != nil {
		return err
	}
	return put(ctx, client, name, seen, value)
}

// Restore makes a new version with the value of an older one. seen is as for
// SetValue.
func (s *Service) Restore(ctx context.Context, stageID, name, typed string, seen, number int64) error {
	client, err := s.changing(stageID, name, typed)
	if err != nil {
		return err
	}
	value, err := reveal(ctx, client, name, number)
	if err != nil {
		return err
	}
	return put(ctx, client, name, seen, value)
}

// put changes the value and nothing else. AWS does not promise to keep what a
// request leaves out. Without its key, for example, it would encrypt a secret
// value with the default one.
func put(ctx context.Context, client ssmAPI, name string, seen int64, value string) error {
	current, err := describeOne(ctx, client, name)
	if err != nil {
		return err
	}
	if current.Version != seen {
		return errChanged
	}
	in := &ssm.PutParameterInput{
		Name: &name, Value: &value, Overwrite: aws.Bool(true), Type: current.Type, Tier: current.Tier,
		Description: current.Description, AllowedPattern: current.AllowedPattern, DataType: current.DataType,
	}
	if current.Type == types.ParameterTypeSecureString {
		in.KeyId = current.KeyId
	}
	_, err = client.PutParameter(ctx, in, once)
	return err
}

// once stops the SDK from repeating a request whose answer got lost. It would
// make another version, or not find what it has just deleted.
func once(o *ssm.Options) { o.Retryer = aws.NopRetryer{} }

// Delete deletes a parameter with all its versions, for good.
func (s *Service) Delete(ctx context.Context, stageID, name, typed string) error {
	client, err := s.changing(stageID, name, typed)
	if err != nil {
		return err
	}
	_, err = client.DeleteParameter(ctx, &ssm.DeleteParameterInput{Name: &name}, once)
	return err
}

func reveal(ctx context.Context, client ssmAPI, name string, number int64) (string, error) {
	out, err := client.GetParameter(ctx, &ssm.GetParameterInput{Name: aws.String(versionName(name, number)), WithDecryption: aws.Bool(true)})
	if err != nil {
		return "", err
	}
	return aws.ToString(out.Parameter.Value), nil
}

func versionName(name string, number int64) string { return fmt.Sprintf("%s:%d", name, number) }
