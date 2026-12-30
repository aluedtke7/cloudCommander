// Package stage holds the AWS accounts and regions the user works with.
package stage

import (
	"crypto/rand"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/aluedtke7/cloudCommander/internal/jsonfile"
)

// Method is the way to sign in.
type Method string

const (
	MethodSSO     Method = "sso"     // IAM Identity Center
	MethodProfile Method = "profile" // a profile from ~/.aws
	MethodRole    Method = "role"    // assume a role, starting from a profile
	MethodKey     Method = "key"     // access key, the secret is in the keychain
)

// Protection says what a change in AWS needs before it happens.
type Protection string

const (
	ProtectionReadOnly Protection = "readonly" // no changes at all
	ProtectionConfirm  Protection = "confirm"  // a confirmation
	ProtectionType     Protection = "type"     // typing the name of the resource
)

// Color marks a stage, next to its name.
type Color string

const (
	ColorTeal   Color = "teal"
	ColorOrange Color = "orange"
	ColorBlue   Color = "blue"
	ColorViolet Color = "violet"
	ColorGray   Color = "gray"
)

// Login says how to get credentials. Which fields are set depends on Method.
// It never contains a secret.
type Login struct {
	Method Method `json:"method"`

	// IAM Identity Center
	StartURL  string `json:"startUrl,omitempty"`
	SSORegion string `json:"ssoRegion,omitempty"`
	RoleName  string `json:"roleName,omitempty"`

	// Profile is the profile to use, or to start from when assuming a role.
	Profile   string `json:"profile,omitempty"`
	RoleARN   string `json:"roleArn,omitempty"`
	MFASerial string `json:"mfaSerial,omitempty"`

	AccessKeyID string `json:"accessKeyId,omitempty"`
}

// Stage is an AWS account with a region.
type Stage struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Color      Color      `json:"color"`
	AccountID  string     `json:"accountId"`
	Region     string     `json:"region"`
	Protection Protection `json:"protection"`
	Login      Login      `json:"login"`
	// PathName is what the stage is called in the names of parameters, such as
	// "prod" in /prod/orders/db. A comparison replaces it by that of the other
	// stage. Empty if the names are the same everywhere.
	PathName string `json:"pathName,omitempty"`
}

var (
	regionPattern  = regexp.MustCompile(`^[a-z]{2,}(-[a-z]+)+-\d+$`)
	accountPattern = regexp.MustCompile(`^\d{12}$`)
	rolePattern    = regexp.MustCompile(`^arn:[a-z-]+:iam::\d{12}:role/.+$`)
)

// ErrUnknown is returned for an ID that belongs to no stage.
var ErrUnknown = errors.New("unknown stage")

// normalised trims what the user typed and replaces unknown values. An unknown
// protection becomes the strictest one that still allows changes.
func (s Stage) normalised() Stage {
	for _, field := range []*string{
		&s.Name, &s.AccountID, &s.Region, &s.Login.StartURL, &s.Login.SSORegion, &s.Login.RoleName,
		&s.Login.Profile, &s.Login.RoleARN, &s.Login.MFASerial, &s.Login.AccessKeyID, &s.PathName,
	} {
		*field = strings.TrimSpace(*field)
	}
	s.PathName = strings.Trim(s.PathName, "/")
	switch s.Protection {
	case ProtectionReadOnly, ProtectionConfirm:
	default:
		s.Protection = ProtectionType
	}
	switch s.Color {
	case ColorTeal, ColorOrange, ColorBlue, ColorViolet:
	default:
		s.Color = ColorGray
	}
	return s
}

// ErrReadOnly is returned for a change in a stage that allows none.
var ErrReadOnly = errors.New("the stage is read-only")

// ErrNotConfirmed is returned if the user has not typed the name of the resource.
var ErrNotConfirmed = errors.New("the name of the resource does not match")

// Allow reports whether a change of resource may happen. typed is what the user
// has typed to confirm it, which counts only if the stage asks for it.
func (s Stage) Allow(resource, typed string) error {
	switch s.Protection {
	case ProtectionConfirm:
		return nil
	case ProtectionReadOnly:
		return ErrReadOnly
	}
	if resource == "" || typed != resource {
		return ErrNotConfirmed
	}
	return nil
}

// Validate reports the first thing that is missing or malformed.
func (s Stage) Validate() error {
	switch {
	case s.Name == "":
		return errors.New("the name is missing")
	case !regionPattern.MatchString(s.Region):
		return fmt.Errorf("%q is not a region", s.Region)
	case s.AccountID != "" && !accountPattern.MatchString(s.AccountID):
		return fmt.Errorf("%q is not an account ID", s.AccountID)
	case strings.Contains(s.PathName, "/"):
		return fmt.Errorf("%q is more than one part of a path", s.PathName)
	}
	return s.Login.Validate()
}

// Validate reports the first thing that is missing or malformed.
func (l Login) Validate() error {
	switch l.Method {
	case MethodSSO:
		if err := ValidateSession(l.StartURL, l.SSORegion); err != nil {
			return err
		}
		if l.RoleName == "" {
			return errors.New("the role is missing")
		}
	case MethodProfile:
		if l.Profile == "" {
			return errors.New("the profile is missing")
		}
	case MethodRole:
		if l.Profile == "" {
			return errors.New("the profile is missing")
		}
		if !rolePattern.MatchString(l.RoleARN) {
			return fmt.Errorf("%q is not the ARN of a role", l.RoleARN)
		}
	case MethodKey:
		if l.AccessKeyID == "" {
			return errors.New("the access key ID is missing")
		}
	default:
		return fmt.Errorf("unknown sign-in method %q", l.Method)
	}
	return nil
}

// ValidateSession checks the address of an IAM Identity Center. The app opens
// a web page and sends requests based on it.
func ValidateSession(startURL, region string) error {
	u, err := url.Parse(startURL)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return fmt.Errorf("%q is not an https address", startURL)
	}
	if !regionPattern.MatchString(region) {
		return fmt.Errorf("%q is not a region", region)
	}
	return nil
}

// Store keeps the stages on disk, in the order the user added them.
type Store struct {
	path   string
	mu     sync.Mutex
	stages []Stage
}

// Open reads the stages from path. The returned store is usable even if err is
// not nil; it is then empty.
func Open(path string) (*Store, error) {
	var stages []Stage
	err := jsonfile.Read(path, &stages)
	if err != nil {
		stages = nil
	}
	for i := range stages {
		stages[i] = stages[i].normalised()
	}
	return &Store{path: path, stages: stages}, err
}

// All returns all stages.
func (s *Store) All() []Stage {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.stages)
}

// Get returns one stage.
func (s *Store) Get(id string) (Stage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if i := s.index(id); i >= 0 {
		return s.stages[i], nil
	}
	return Stage{}, ErrUnknown
}

// NewID returns an ID for a stage that is about to be added.
func NewID() string { return strings.ToLower(rand.Text()[:12]) }

// Put adds a stage, or replaces the one with the same ID.
func (s *Store) Put(stage Stage) (Stage, error) {
	stage = stage.normalised()
	if stage.ID == "" {
		return Stage{}, errors.New("the ID is missing")
	}
	if err := stage.Validate(); err != nil {
		return Stage{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, other := range s.stages {
		if other.ID != stage.ID && strings.EqualFold(other.Name, stage.Name) {
			return Stage{}, fmt.Errorf("there already is a stage named %q", other.Name)
		}
	}
	next := slices.Clone(s.stages)
	if i := s.index(stage.ID); i >= 0 {
		next[i] = stage
	} else {
		next = append(next, stage)
	}
	return stage, s.write(next)
}

// Remove deletes a stage.
func (s *Store) Remove(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.index(id)
	if i < 0 {
		return ErrUnknown
	}
	return s.write(slices.Delete(slices.Clone(s.stages), i, i+1))
}

func (s *Store) index(id string) int {
	return slices.IndexFunc(s.stages, func(stage Stage) bool { return stage.ID == id })
}

func (s *Store) write(next []Stage) error {
	if err := jsonfile.Write(s.path, next); err != nil {
		return err
	}
	s.stages = next
	return nil
}
