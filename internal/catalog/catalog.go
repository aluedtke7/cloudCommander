// Package catalog knows the names of the resources in every stage. It finds
// them, also in another stage, and remembers the favourites of the user.
package catalog

import (
	"context"
	"path"
	"sync"
	"time"

	"github.com/aluedtke7/cloudCommander/internal/jsonfile"
)

// Kind says what a resource is.
type Kind string

const (
	StateMachine Kind = "stateMachine"
	Cluster      Kind = "cluster"
	ECSService   Kind = "service"
	LogGroup     Kind = "logGroup"
	Function     Kind = "function"
	Repository   Kind = "repository"
	Instance     Kind = "instance"
	Queue        Kind = "queue"
	Dashboard    Kind = "dashboard"
	Parameter    Kind = "parameter"
	Secret       Kind = "secret"
	Topic        Kind = "topic"
	// API is an API of API Gateway, with all its stages.
	API Kind = "api"
	// Table is a table of DynamoDB.
	Table Kind = "table"
	// Database is an instance or a cluster of RDS.
	Database Kind = "database"
	// Cache is a cache of ElastiCache.
	Cache Kind = "cache"
	// TaskDefinition is a family of revisions.
	TaskDefinition Kind = "taskDefinition"
)

// lifetime is how long names are used before they are read again.
const lifetime = 5 * time.Minute

// Resource is something in a stage that has a view of its own.
type Resource struct {
	Kind Kind   `json:"kind"`
	ID   string `json:"id"` // the ARN, the name of a log group, a dashboard, a parameter, a table or a task definition, the ID of an instance or an API, or the URL of a queue
	Name string `json:"name"`
	// Parent is the ARN of the cluster that a service runs in, the kind of
	// an API, or "cluster" for a cluster of RDS.
	Parent string `json:"parent"`
}

// Source lists all resources of a kind in a stage.
type Source func(ctx context.Context, stageID string) ([]Resource, error)

type key struct {
	stageID string
	kind    Kind
}

type names struct {
	resources []Resource
	read      time.Time
}

// Service gives the frontend access to the names and the favourites.
type Service struct {
	sources    map[Kind]Source
	favourites *jsonfile.Store[[]Favourite]
	changed    func([]Favourite)

	mu         sync.Mutex
	known      map[key]names
	generation int // counts how often the names were forgotten
}

// New returns a service that reads the names from sources. It keeps the
// favourites in the file at path, tells changed about them, and returns an error
// if it cannot read them, together with a usable service.
func New(sources map[Kind]Source, path string, changed func([]Favourite)) (*Service, error) {
	favourites, err := jsonfile.OpenStore[[]Favourite](path)
	return &Service{sources: sources, favourites: favourites, changed: changed, known: map[key]names{}}, err
}

// Resources lists the resources of a kind in a stage. New ones may be missing
// for some minutes.
func (s *Service) Resources(ctx context.Context, stageID string, kind Kind) ([]Resource, error) {
	s.mu.Lock()
	known, ok := s.known[key{stageID, kind}]
	s.mu.Unlock()
	if ok && time.Since(known.read) < lifetime {
		return known.resources, nil
	}
	return s.read(ctx, stageID, kind)
}

// Forget makes the next request read the names again, because the stages have
// changed and may belong to other accounts now.
func (s *Service) Forget() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.generation++
	clear(s.known)
}

func (s *Service) read(ctx context.Context, stageID string, kind Kind) ([]Resource, error) {
	s.mu.Lock()
	generation := s.generation
	s.mu.Unlock()
	resources, err := s.sources[kind](ctx, stageID)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if generation == s.generation {
		s.known[key{stageID, kind}] = names{resources, time.Now()}
	}
	return resources, nil
}

// Match is the result of looking for a resource.
type Match struct {
	Found    bool     `json:"found"`
	Resource Resource `json:"resource"`
}

// Counterpart looks for the resource of the same kind and name in another
// stage. Of several services it prefers the one in a cluster of the same name.
func (s *Service) Counterpart(ctx context.Context, stageID string, resource Resource) (Match, error) {
	resources, err := s.Resources(ctx, stageID, resource.Kind)
	if err != nil {
		return Match{}, err
	}
	if match := resource.sameIn(resources); match.Found {
		return match, nil
	}
	// It may be new.
	if resources, err = s.read(ctx, stageID, resource.Kind); err != nil {
		return Match{}, err
	}
	return resource.sameIn(resources), nil
}

func (r Resource) sameIn(resources []Resource) (match Match) {
	for _, other := range resources {
		if other.Name != r.Name {
			continue
		}
		if path.Base(other.Parent) == path.Base(r.Parent) {
			return Match{true, other}
		}
		if !match.Found {
			match = Match{true, other}
		}
	}
	return match
}
