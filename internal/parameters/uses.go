package parameters

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
)

// UseKind says what uses a parameter.
type UseKind string

const (
	UseService  UseKind = "service"  // of ECS
	UseTask     UseKind = "task"     // tasks of ECS without a service
	UseFunction UseKind = "function" // of Lambda
)

// Reference is a place where the name or the ARN of a setting is written, such
// as a variable of a container.
type Reference struct {
	Kind UseKind
	// ARN is that of the service or the function, and empty for others.
	ARN string
	// Name is that of the service, of the task definition or of the function.
	Name    string
	Cluster string // ARN, for ECS
	// Definition is the revision of the task definition, for ECS.
	Definition string
	Variable   string
	Value      string
	AtStart    bool
	Tasks      []TaskStart
}

// ReferenceSource lists the references in a stage. Values that are no names, see
// IsName, may be left out.
type ReferenceSource func(ctx context.Context, stageID string) ([]Reference, error)

// Use is something that uses a parameter.
type Use struct {
	Kind UseKind `json:"kind"`
	// ARN is that of the service or the function, and empty for others.
	ARN  string `json:"arn"`
	Name string `json:"name"`
	// Cluster is the ARN of the cluster, for ECS.
	Cluster   string   `json:"cluster"`
	Variables []string `json:"variables"`
	// AtStart is true if ECS hands over the value when a task starts. Otherwise,
	// the program reads the parameter itself, and nobody knows when.
	AtStart bool `json:"atStart"`
	// Selector is the version or the label it asks for, or empty for the latest.
	Selector string `json:"selector"`
	// Tasks are those that run at the moment, for ECS.
	Tasks []TaskStart `json:"tasks"`
}

// TaskStart is when a task was started.
type TaskStart struct {
	Created time.Time `json:"created"`
	// Started is nil until all containers run.
	Started *time.Time `json:"started"`
}

// Uses is what uses a parameter.
type Uses struct {
	Uses []Use `json:"uses"`
	// Error says why some may be missing.
	Error string `json:"error"`
}

const ssmARN = ":ssm:"

// IsName reports whether a value looks like the name of a parameter. A name
// without a path looks like anything else, so it does not count.
func IsName(value string) bool {
	return strings.HasPrefix(value, "/") || strings.HasPrefix(value, "arn:") && strings.Contains(value, ssmARN)
}

// lifetime is how long references are used before they are read again. The user
// may look at one parameter after the other.
const lifetime = time.Minute

// Uses returns what uses a parameter, given its name and ARN. With fresh, it does
// not rely on what it has read a moment ago.
func (s *Service) Uses(ctx context.Context, stageID, name, arn string, fresh bool) (Uses, error) {
	since := time.Now()
	if !fresh {
		since = since.Add(-lifetime)
	}
	found := make([][]Reference, len(s.sources))
	errs := make([]error, len(s.sources))
	var wg sync.WaitGroup
	for i, source := range s.sources {
		wg.Go(func() {
			// Each is remembered on its own, because one may never work without a permission.
			found[i], errs[i] = s.references.Get(ctx, fmt.Sprintf("%s|%d", stageID, i), since, func() ([]Reference, error) { return source(ctx, stageID) })
		})
	}
	wg.Wait()
	result := Uses{Uses: usesOf(slices.Concat(found...), name, arn)}
	if err := errors.Join(errs...); err != nil {
		result.Error = err.Error()
	}
	return result, ctx.Err()
}

// Forget makes the next request read the references again, because the stages
// have changed and may belong to other accounts now.
//
//wails:ignore
func (s *Service) Forget() { s.references.Forget() }

// useKey tells which references are shown as one use.
type useKey struct {
	kind                         UseKind
	arn, name, cluster, selector string
	atStart                      bool
}

func usesOf(references []Reference, name, arn string) []Use {
	found := map[useKey]*Use{}
	counted := map[useKey]map[string]bool{} // the definitions whose tasks are in the use
	for _, r := range references {
		selector, ok := selectorIn(r.Value, name, arn)
		if !ok {
			continue
		}
		key := useKey{r.Kind, r.ARN, r.Name, r.Cluster, selector, r.AtStart}
		use := found[key]
		if use == nil {
			use = &Use{Kind: r.Kind, ARN: r.ARN, Name: r.Name, Cluster: r.Cluster, Variables: []string{}, AtStart: r.AtStart, Selector: selector, Tasks: []TaskStart{}}
			found[key], counted[key] = use, map[string]bool{}
		}
		if r.Variable != "" && !slices.Contains(use.Variables, r.Variable) {
			use.Variables = append(use.Variables, r.Variable)
		}
		// A task with two variables for the parameter is still a single one.
		if !counted[key][r.Definition] {
			counted[key][r.Definition] = true
			use.Tasks = append(use.Tasks, r.Tasks...)
		}
	}
	uses := make([]Use, 0, len(found))
	for _, use := range found {
		uses = append(uses, *use)
	}
	order := []UseKind{UseService, UseTask, UseFunction}
	slices.SortFunc(uses, func(a, b Use) int {
		return cmp.Or(cmp.Compare(slices.Index(order, a.Kind), slices.Index(order, b.Kind)), strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)),
			cmp.Compare(a.ARN, b.ARN), cmp.Compare(a.Cluster, b.Cluster), cmp.Compare(a.Selector, b.Selector), compareBool(a.AtStart, b.AtStart))
	})
	return uses
}

func compareBool(a, b bool) int {
	switch {
	case a == b:
		return 0
	case a:
		return -1
	default:
		return 1
	}
}

// selectorIn reports whether a value stands for a parameter, and which version or
// label it asks for. Names cannot contain a colon.
func selectorIn(value, name, arn string) (selector string, ok bool) {
	for _, known := range []string{name, arn} {
		rest, found := strings.CutPrefix(value, known)
		if !found || known == "" {
			continue
		}
		if rest == "" {
			return "", true
		}
		if selector, found := strings.CutPrefix(rest, ":"); found {
			return selector, true
		}
	}
	return "", false
}
