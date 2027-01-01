// Package uses finds out what uses a setting that is stored in AWS, such as a
// parameter or a secret, or what uses a table.
package uses

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/aluedtke7/cloudCommander/internal/memo"
)

// Kind says what uses a setting.
type Kind string

const (
	Service  Kind = "service"  // of ECS
	Task     Kind = "task"     // tasks of ECS without a service
	Function Kind = "function" // of Lambda
	// StateMachine is one of Step Functions. Its variables are the names of steps.
	StateMachine Kind = "stateMachine"
)

// Reference is a place where the name or the ARN of a setting is written, such
// as a variable of a container.
type Reference struct {
	Kind Kind
	// ARN is that of the service or the function, and empty for others.
	ARN string
	// Name is that of the service, of the task definition or of the function.
	Name    string
	Cluster string // ARN, for ECS
	// Definition is the task definition with its revision, for ECS.
	Definition string
	// Variable is what the program calls it. It is empty for the settings of the
	// log of a container.
	Variable string
	// Value is the ARN or the name of the setting, as Names.Find returns it.
	Value string
	// AtStart is true if ECS hands over the setting when a task starts. Otherwise
	// the program only knows what it is called, and reads it whenever it likes.
	AtStart bool
	// Registry is true for the login of the registry with the image. ECS takes a
	// plain name there for that of a secret, and elsewhere for that of a parameter.
	Registry bool
	// Tasks are those that run at the moment, for ECS.
	Tasks []TaskStart
}

// TaskStart is when a task was started.
type TaskStart struct {
	Created time.Time `json:"created"`
	// Started is nil until all containers run.
	Started *time.Time `json:"started"`
}

// Names tells the names of settings from other values.
type Names struct {
	// Key is another one if the function gives other answers.
	Key string
	// Is reports whether a value may be the name or the ARN of a setting.
	Is func(value string) bool
	// Part takes the place of Is if only a part of a value is the name, such as the
	// host in an address. It returns that part, or nothing.
	Part func(value string) string
}

// Find returns the name in a value. The rest may be confidential, such as a
// password in an address, so a source must not keep it.
func (n Names) Find(value string) (name string, ok bool) {
	if n.Part != nil {
		name = n.Part(value)
		return name, name != ""
	}
	return value, n.Is(value)
}

// Source lists the references in a stage. Variables often contain secrets, so it
// must not keep the values of those that are no names.
type Source func(ctx context.Context, stageID string, names Names) ([]Reference, error)

// Use is something that uses a setting.
type Use struct {
	Kind Kind `json:"kind"`
	// ARN is that of the service or the function, and empty for others.
	ARN  string `json:"arn"`
	Name string `json:"name"`
	// Cluster is the ARN of the cluster, for ECS.
	Cluster   string   `json:"cluster"`
	Variables []string `json:"variables"`
	// AtStart is true if ECS hands over the value when a task starts. Otherwise,
	// the program reads the setting itself, and nobody knows when.
	AtStart bool `json:"atStart"`
	// Selector is the version or the label it asks for, or empty for the latest.
	Selector string `json:"selector"`
	// Tasks are those that run at the moment, for ECS.
	Tasks []TaskStart `json:"tasks"`
}

// Uses is what uses a setting.
type Uses struct {
	Uses []Use `json:"uses"`
	// Error says why some may be missing.
	Error string `json:"error"`
}

// lifetime is how long references are used before they are read again. The user
// may look at one setting after the other.
const lifetime = time.Minute

// Finder finds the uses of the settings of one AWS service.
type Finder struct {
	namesOf    func(ctx context.Context, stageID string) (Names, error)
	sources    []Source
	names      memo.Memo[Names]       // by stage
	references memo.Memo[[]Reference] // by stage, number of the source and names
}

// NewFinder returns a finder that looks into the sources. If namesOf returns an
// error, its names must still be usable.
func NewFinder(namesOf func(ctx context.Context, stageID string) (Names, error), sources []Source) *Finder {
	return &Finder{namesOf: namesOf, sources: sources}
}

// Find returns the uses of a setting. refers reports whether a reference stands
// for it, and which version it asks for. With fresh, it does not rely on what it has
// read a moment ago.
func (f *Finder) Find(ctx context.Context, stageID string, fresh bool, refers func(Reference) (selector string, ok bool)) (Uses, error) {
	since := time.Now()
	if !fresh {
		since = since.Add(-lifetime)
	}
	names, err := f.names.Get(ctx, stageID, since, func() (Names, error) { return f.namesOf(ctx, stageID) })
	if ctx.Err() != nil {
		return Uses{Uses: []Use{}}, ctx.Err()
	}
	found := make([][]Reference, len(f.sources))
	errs := make([]error, len(f.sources))
	var wg sync.WaitGroup
	for i, source := range f.sources {
		wg.Go(func() {
			// Each is remembered on its own, because one may never work without a permission.
			key := fmt.Sprintf("%s|%d|%s", stageID, i, names.Key)
			found[i], errs[i] = f.references.Get(ctx, key, since, func() ([]Reference, error) { return source(ctx, stageID, names) })
		})
	}
	wg.Wait()
	result := Uses{Uses: usesOf(slices.Concat(found...), refers)}
	if err := errors.Join(append(errs, err)...); err != nil {
		result.Error = err.Error()
	}
	return result, ctx.Err()
}

// Forget makes the next request read everything again, because the stages have
// changed and may belong to other accounts now.
func (f *Finder) Forget() {
	f.names.Forget()
	f.references.Forget()
}

// useKey tells which references are shown as one use.
type useKey struct {
	kind                         Kind
	arn, name, cluster, selector string
	atStart                      bool
}

func usesOf(references []Reference, refers func(Reference) (string, bool)) []Use {
	found := map[useKey]*Use{}
	counted := map[useKey]map[string]bool{} // the definitions whose tasks are in the use
	for _, r := range references {
		selector, ok := refers(r)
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
		// A task with two variables for the setting is still a single one.
		if !counted[key][r.Definition] {
			counted[key][r.Definition] = true
			use.Tasks = append(use.Tasks, r.Tasks...)
		}
	}
	uses := make([]Use, 0, len(found))
	for _, use := range found {
		uses = append(uses, *use)
	}
	order := []Kind{Service, Task, Function, StateMachine}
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
