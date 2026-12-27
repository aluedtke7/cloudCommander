package ecr

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/ecr"
	"github.com/aws/aws-sdk-go-v2/service/ecr/types"
)

// ScanState says how far the search for vulnerabilities in an image is.
type ScanState string

const (
	ScanNone    ScanState = "none" // not scanned
	ScanRunning ScanState = "running"
	ScanDone    ScanState = "done"
	// ScanOutdated has results, but AWS does not look for new ones any more.
	ScanOutdated    ScanState = "outdated"
	ScanUnsupported ScanState = "unsupported"
	ScanFailed      ScanState = "failed"
)

// Scan is how many vulnerabilities AWS has found in an image.
type Scan struct {
	State ScanState `json:"state"`
	// Reason is what AWS says about a scan without current results.
	Reason   string `json:"reason"`
	Critical int    `json:"critical"`
	High     int    `json:"high"`
	Medium   int    `json:"medium"`
	Low      int    `json:"low"`
	// Other counts those that are less important or not rated yet.
	Other     int        `json:"other"`
	Completed *time.Time `json:"completed"`
}

func newScan(out *ecr.DescribeImageScanFindingsOutput) Scan {
	scan := Scan{State: ScanNone}
	if status := out.ImageScanStatus; status != nil {
		scan.State = stateOf(status.Status)
		if scan.State != ScanDone && scan.State != ScanRunning {
			scan.Reason = aws.ToString(status.Description)
		}
	}
	if out.ImageScanFindings == nil {
		return scan
	}
	scan.Completed = out.ImageScanFindings.ImageScanCompletedAt
	for severity, count := range out.ImageScanFindings.FindingSeverityCounts {
		switch types.FindingSeverity(severity) {
		case types.FindingSeverityCritical:
			scan.Critical = int(count)
		case types.FindingSeverityHigh:
			scan.High = int(count)
		case types.FindingSeverityMedium:
			scan.Medium = int(count)
		case types.FindingSeverityLow:
			scan.Low = int(count)
		default:
			scan.Other += int(count)
		}
	}
	return scan
}

func stateOf(status types.ScanStatus) ScanState {
	switch status {
	case types.ScanStatusComplete, types.ScanStatusActive: // active ones are repeated for new vulnerabilities
		return ScanDone
	case types.ScanStatusInProgress, types.ScanStatusPending:
		return ScanRunning
	case types.ScanStatusScanEligibilityExpired:
		return ScanOutdated
	case types.ScanStatusUnsupportedImage:
		return ScanUnsupported
	default:
		return ScanFailed
	}
}

// Scan returns how many vulnerabilities an image has. ECR has a summary in the
// list of images too, but the current basic scanning does not fill it.
func (s *Service) Scan(ctx context.Context, stageID, repository, digest string) (Scan, error) {
	client, err := s.client(stageID)
	if err != nil {
		return Scan{}, err
	}
	return scanOf(ctx, client, repository, digest)
}

func scanOf(ctx context.Context, client api, repository, digest string) (Scan, error) {
	out, err := client.DescribeImageScanFindings(ctx, &ecr.DescribeImageScanFindingsInput{
		RepositoryName: &repository, ImageId: &types.ImageIdentifier{ImageDigest: &digest}, MaxResults: aws.Int32(1),
	})
	if notScanned(err) {
		return Scan{State: ScanNone}, nil
	}
	if err != nil {
		return Scan{}, err
	}
	return newScan(out), nil
}

func notScanned(err error) bool {
	var missing *types.ScanNotFoundException
	return errors.As(err, &missing)
}

// Finding is a vulnerability in an image.
type Finding struct {
	// ID is its number, like CVE-2026-1234.
	ID string `json:"id"`
	// Severity is as AWS writes it, like HIGH.
	Severity string    `json:"severity"`
	URL      string    `json:"url"`
	Packages []Package `json:"packages"`
}

// Package is software with a vulnerability.
type Package struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	// Fixed is the version without it, or empty if none is known.
	Fixed string `json:"fixed"`
}

// Findings are the vulnerabilities in an image, the most severe first.
type Findings struct {
	Findings []Finding `json:"findings"`
	// More is true if there are others that were not read.
	More bool `json:"more"`
}

// maxFindingPages limits how long a call takes.
const maxFindingPages = 5

// severities are in the order in which they matter.
var severities = []string{"CRITICAL", "HIGH", "MEDIUM", "LOW", "INFORMATIONAL"}

func rank(severity string) int {
	if i := slices.Index(severities, severity); i >= 0 {
		return i
	}
	return len(severities)
}

// Findings returns the vulnerabilities in an image.
func (s *Service) Findings(ctx context.Context, stageID, repository, digest string) (Findings, error) {
	client, err := s.client(stageID)
	if err != nil {
		return Findings{}, err
	}
	found := Findings{Findings: []Finding{}}
	pages := ecr.NewDescribeImageScanFindingsPaginator(client, &ecr.DescribeImageScanFindingsInput{
		RepositoryName: &repository, ImageId: &types.ImageIdentifier{ImageDigest: &digest}, MaxResults: aws.Int32(pageSize),
	})
	for range maxFindingPages {
		page, err := pages.NextPage(ctx)
		if notScanned(err) {
			return found, nil
		}
		if err != nil {
			return Findings{}, err
		}
		if page.ImageScanFindings != nil {
			for _, f := range page.ImageScanFindings.Findings {
				found.Findings = append(found.Findings, basicFinding(f))
			}
			for _, f := range page.ImageScanFindings.EnhancedFindings {
				found.Findings = append(found.Findings, enhancedFinding(f))
			}
		}
		if !pages.HasMorePages() {
			break
		}
	}
	found.More = pages.HasMorePages()
	slices.SortStableFunc(found.Findings, func(a, b Finding) int {
		return cmp.Or(rank(a.Severity)-rank(b.Severity), strings.Compare(a.ID, b.ID))
	})
	return found, nil
}

func basicFinding(f types.ImageScanFinding) Finding {
	attributes := map[string]string{}
	for _, a := range f.Attributes {
		attributes[aws.ToString(a.Key)] = aws.ToString(a.Value)
	}
	finding := Finding{ID: aws.ToString(f.Name), Severity: string(f.Severity), URL: aws.ToString(f.Uri), Packages: []Package{}}
	if name := attributes["package_name"]; name != "" {
		finding.Packages = append(finding.Packages, Package{Name: name, Version: attributes["package_version"]})
	}
	return finding
}

// noFix is what Amazon Inspector writes in place of a version.
const noFix = "NotAvailable"

func enhancedFinding(f types.EnhancedImageScanFinding) Finding {
	finding := Finding{ID: aws.ToString(f.Title), Severity: aws.ToString(f.Severity), Packages: []Package{}}
	details := f.PackageVulnerabilityDetails
	if details == nil {
		return finding
	}
	finding.ID, finding.URL = aws.ToString(details.VulnerabilityId), aws.ToString(details.SourceUrl)
	for _, p := range details.VulnerablePackages {
		fixed := aws.ToString(p.FixedInVersion)
		if fixed == noFix {
			fixed = ""
		}
		finding.Packages = append(finding.Packages, Package{Name: aws.ToString(p.Name), Version: aws.ToString(p.Version), Fixed: fixed})
	}
	return finding
}
