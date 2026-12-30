package secretsmanager

import (
	"cmp"
	"context"
	"encoding/base64"
	"slices"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager/types"
)

// Details is a secret with its versions.
type Details struct {
	Secret   Secret    `json:"secret"`
	Tags     []Tag     `json:"tags"`
	Replicas []Replica `json:"replicas"`
	// Versions are those in use, the newest first.
	Versions []Version `json:"versions"`
	// VersionsError says why the versions have no dates. That needs a permission of
	// its own.
	VersionsError string `json:"versionsError"`
}

// Tag is a tag of a secret.
type Tag struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// Replica is a copy of a secret in another region.
type Replica struct {
	Region string `json:"region"`
	// Status is InSync, InProgress or Failed.
	Status  string `json:"status"`
	Message string `json:"message"`
}

// The labels that AWS gives to versions. One version may have several.
const (
	StageCurrent  = "AWSCURRENT"
	StagePending  = "AWSPENDING"
	StagePrevious = "AWSPREVIOUS"
)

// Version is a value that a secret has or had.
type Version struct {
	ID string `json:"id"`
	// Stages are the labels of the version.
	Stages []string `json:"stages"`
	// Unfinished is true if a rotation has begun with this version, but has not
	// made it the current one.
	Unfinished bool       `json:"unfinished"`
	Created    *time.Time `json:"created"`
	// Accessed is the day somebody has read this version.
	Accessed *time.Time `json:"accessed"`
}

func newVersion(id string, stages []string, created, accessed *time.Time) Version {
	stages = slices.Sorted(slices.Values(stages))
	return Version{
		ID: id, Stages: append([]string{}, stages...), Created: created, Accessed: accessed,
		// Afterwards, the label may stay on what is the current version then.
		Unfinished: slices.Contains(stages, StagePending) && !slices.Contains(stages, StageCurrent) && !slices.Contains(stages, StagePrevious),
	}
}

// Details returns a secret with its versions.
func (s *Service) Details(ctx context.Context, stageID, arn string) (Details, error) {
	client, err := s.client(stageID)
	if err != nil {
		return Details{}, err
	}
	out, err := client.DescribeSecret(ctx, &secretsmanager.DescribeSecretInput{SecretId: &arn})
	if err != nil {
		return Details{}, err
	}
	d := Details{Secret: described(out), Tags: []Tag{}, Replicas: []Replica{}}
	for _, t := range out.Tags {
		d.Tags = append(d.Tags, Tag{Key: aws.ToString(t.Key), Value: aws.ToString(t.Value)})
	}
	slices.SortFunc(d.Tags, func(a, b Tag) int { return strings.Compare(a.Key, b.Key) })
	for _, r := range out.ReplicationStatus {
		d.Replicas = append(d.Replicas, Replica{Region: aws.ToString(r.Region), Status: string(r.Status), Message: aws.ToString(r.StatusMessage)})
	}
	slices.SortFunc(d.Replicas, func(a, b Replica) int { return strings.Compare(a.Region, b.Region) })
	if d.Versions, err = versions(ctx, client, arn); err != nil {
		d.VersionsError = err.Error()
		// The description knows the versions too, but not how old they are.
		d.Versions = []Version{}
		for id, stages := range out.VersionIdsToStages {
			d.Versions = append(d.Versions, newVersion(id, stages, nil, nil))
		}
	}
	slices.SortFunc(d.Versions, compareVersions)
	return d, ctx.Err()
}

// described turns the answer about a single secret into the same as in a list.
func described(out *secretsmanager.DescribeSecretOutput) Secret {
	return newSecret(types.SecretListEntry{
		ARN: out.ARN, Name: out.Name, Description: out.Description, CreatedDate: out.CreatedDate, LastChangedDate: out.LastChangedDate,
		LastAccessedDate: out.LastAccessedDate, DeletedDate: out.DeletedDate, RotationEnabled: out.RotationEnabled, NextRotationDate: out.NextRotationDate,
		LastRotatedDate: out.LastRotatedDate, RotationLambdaARN: out.RotationLambdaARN, RotationRules: out.RotationRules,
		OwningService: out.OwningService, PrimaryRegion: out.PrimaryRegion, KmsKeyId: out.KmsKeyId,
	})
}

func versions(ctx context.Context, client secretsAPI, arn string) ([]Version, error) {
	found := []Version{}
	pages := secretsmanager.NewListSecretVersionIdsPaginator(client, &secretsmanager.ListSecretVersionIdsInput{SecretId: &arn, MaxResults: aws.Int32(pageSize)})
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return nil, err
		}
		for _, v := range page.Versions {
			found = append(found, newVersion(aws.ToString(v.VersionId), v.VersionStages, v.CreatedDate, v.LastAccessedDate))
		}
	}
	return found, nil
}

// compareVersions puts the newest first. Without dates, their labels tell the
// order.
func compareVersions(a, b Version) int {
	return cmp.Or(aws.ToTime(b.Created).Compare(aws.ToTime(a.Created)), cmp.Compare(rank(a), rank(b)), strings.Compare(a.ID, b.ID))
}

func rank(v Version) int {
	for i, stage := range []string{StageCurrent, StagePrevious} {
		if slices.Contains(v.Stages, stage) {
			return i + 1
		}
	}
	if v.Unfinished {
		return 0
	}
	return 3
}

// Value is what a version of a secret holds.
type Value struct {
	Text string `json:"text"`
	// Binary is true if the secret is no text. Text is encoded as Base64 then.
	Binary bool `json:"binary"`
}

// Reveal returns the value of a version, or without its ID that of the current
// one. AWS records who has read it. The app
// calls it only if the user asks for the value.
func (s *Service) Reveal(ctx context.Context, stageID, arn, versionID string) (Value, error) {
	client, err := s.client(stageID)
	if err != nil {
		return Value{}, err
	}
	in := &secretsmanager.GetSecretValueInput{SecretId: &arn}
	if versionID != "" {
		in.VersionId = &versionID
	}
	out, err := client.GetSecretValue(ctx, in)
	if err != nil {
		return Value{}, err
	}
	if out.SecretString == nil {
		return Value{Text: base64.StdEncoding.EncodeToString(out.SecretBinary), Binary: true}, nil
	}
	return Value{Text: *out.SecretString}, nil
}
