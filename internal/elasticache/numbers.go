package elasticache

import (
	"context"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/cloudwatch/types"

	"github.com/aluedtke7/cloudCommander/internal/metrics"
)

const (
	// step is how much time a number of a history is about.
	step = 5 * time.Minute
	// history is how far the numbers go back.
	history = 3 * time.Hour
	steps   = int(history / step)
)

// Measured names a cache for CloudWatch, which knows nothing about groups.
type Measured struct {
	Name   string `json:"name"`
	Form   Form   `json:"form"`
	Engine string `json:"engine"`
	Nodes  []Node `json:"nodes"`
}

// Numbers say how well a cache works. The histories have nil for steps without a
// number, oldest first.
type Numbers struct {
	// Memory is how many percent are used, of the fullest node. It is missing for a
	// serverless cache.
	Memory []*float64 `json:"memory"`
	// Bytes is how much a serverless cache has stored. It is missing for others.
	Bytes []*float64 `json:"bytes"`
	// HitRate is how many percent of the reads found something.
	HitRate []*float64 `json:"hitRate"`
	// Evictions are the entries that were deleted in each step to make room.
	Evictions []*float64 `json:"evictions"`
	// Pressure is nil unless the cache deletes entries at the moment.
	Pressure *Pressure `json:"pressure"`
}

// Pressure is what has happened since a cache deletes entries to make room.
type Pressure struct {
	Since time.Time `json:"since"`
	// Earlier is true if it may have begun before the first number.
	Earlier bool `json:"earlier"`
	// Before and After are the hit rates in percent, or nil without any reads.
	Before *float64 `json:"before"`
	After  *float64 `json:"after"`
}

// NodeNumbers are the latest numbers of a node. They are nil if CloudWatch has none
// of late.
type NodeNumbers struct {
	Memory *float64 `json:"memory"` // percent
	CPU    *float64 `json:"cpu"`    // percent
	// Lag is how many seconds a replica is behind.
	Lag *float64 `json:"lag"`
	// Role is empty if it is not known.
	Role Role `json:"role"`
}

// Activity is all numbers of a cache.
type Activity struct {
	Numbers
	// Connections are those of all nodes.
	Connections []*float64 `json:"connections"`
	// Nodes are in the same order as those asked for.
	Nodes []NodeNumbers `json:"nodes"`
	Start time.Time     `json:"start"`
	Step  int           `json:"step"` // seconds
}

func latestStart() time.Time { return time.Now().Truncate(step).Add(-history) }

func query(metric, statistic string, dimensions ...types.Dimension) metrics.Query {
	return metrics.Query{Namespace: "AWS/ElastiCache", Metric: metric, Statistic: statistic, Period: step, Dimensions: dimensions}
}

// place is where CloudWatch counts: a node, or a whole serverless cache.
type place []types.Dimension

func (m Measured) places() []place {
	if m.Form == FormServerless {
		return []place{{metrics.Dimension("clusterId", m.Name)}}
	}
	places := make([]place, len(m.Nodes))
	for i, n := range m.Nodes {
		places[i] = place{metrics.Dimension("CacheClusterId", n.Cluster), metrics.Dimension("CacheNodeId", n.ID)}
	}
	return places
}

func (m Measured) isMemcached() bool { return m.Form != FormServerless && isMemcached(m.Engine) }

// queriesOf ask for the hits, the misses and the evictions of a place, and then for
// its memory: in percent, in bytes of a serverless cache, or the used and the unused
// bytes of Memcached.
func (m Measured) queriesOf(p place) []metrics.Query {
	hits, misses := "CacheHits", "CacheMisses"
	if isMemcached(m.Engine) {
		hits, misses = "GetHits", "GetMisses"
	}
	memory := []metrics.Query{query("DatabaseMemoryUsagePercentage", "Maximum", p...)}
	switch {
	case m.Form == FormServerless:
		memory = []metrics.Query{query("BytesUsedForCache", "Average", p...)}
	case m.isMemcached():
		memory = []metrics.Query{query("BytesUsedForCacheItems", "Average", p...), query("UnusedMemory", "Average", p...)}
	}
	return append([]metrics.Query{query(hits, "Sum", p...), query(misses, "Sum", p...), query("Evictions", "Sum", p...)}, memory...)
}

func (m Measured) queries() []metrics.Query {
	var all []metrics.Query
	for _, p := range m.places() {
		all = append(all, m.queriesOf(p)...)
	}
	return all
}

// Numbers returns the numbers of caches in the same order. AWS charges for every
// number, so do not ask more often than needed.
func (s *Service) Numbers(ctx context.Context, stageID string, caches []Measured) ([]Numbers, error) {
	c, err := s.client(stageID)
	if err != nil {
		return nil, err
	}
	var queries []metrics.Query
	for _, m := range caches {
		queries = append(queries, m.queries()...)
	}
	start := latestStart()
	answers, err := metrics.Histories(ctx, c.cloudWatch, start, step, steps, queries)
	if err != nil {
		return nil, err
	}
	numbers := make([]Numbers, len(caches))
	for i, m := range caches {
		count := len(m.queries())
		numbers[i], _ = m.newNumbers(answers[:count], start)
		answers = answers[count:]
	}
	return numbers, nil
}

// newNumbers also returns the memory of each place in percent.
func (m Measured) newNumbers(answers [][]*float64, start time.Time) (Numbers, [][]*float64) {
	none := func() []*float64 { return make([]*float64, steps) }
	hits, misses := none(), none()
	n := Numbers{Memory: none(), Bytes: none(), Evictions: none()}
	var memory [][]*float64
	for _, p := range m.places() {
		own := answers[:len(m.queriesOf(p))]
		answers = answers[len(own):]
		hits, misses, n.Evictions = metrics.Add(hits, own[0]), metrics.Add(misses, own[1]), metrics.Add(n.Evictions, own[2])
		if m.Form == FormServerless {
			n.Bytes = own[3]
			continue
		}
		used := own[3]
		if m.isMemcached() {
			used = shares(own[3], own[4])
		}
		memory = append(memory, used)
		n.Memory = highest(n.Memory, used)
	}
	n.HitRate = shares(hits, misses)
	n.Pressure = pressureOf(n.Evictions, hits, misses, start)
	return n, memory
}

// shares returns how many percent part is of part and rest together, for each step.
func shares(part, rest []*float64) []*float64 {
	found := make([]*float64, len(part))
	for i := range part {
		found[i] = share(part[i:i+1], rest[i:i+1])
	}
	return found
}

// share adds the numbers up before. It is nil if there are none, or if all are 0.
func share(part, rest []*float64) *float64 {
	p, r := sum(part), sum(rest)
	if p+r == 0 {
		return nil
	}
	percent := 100 * p / (p + r)
	return &percent
}

func sum(values []*float64) float64 {
	total := 0.0
	for _, v := range values {
		if v != nil {
			total += *v
		}
	}
	return total
}

func highest(a, b []*float64) []*float64 {
	found := make([]*float64, len(a))
	for i := range a {
		found[i] = a[i]
		if a[i] == nil || b[i] != nil && *b[i] > *a[i] {
			found[i] = b[i]
		}
	}
	return found
}

// calm is how many steps without evictions end a time of pressure. A cache with few
// writes does not have to make room all the time.
const calm = 6

// pressureOf looks for the begin of the evictions that still go on.
func pressureOf(evictions, hits, misses []*float64, start time.Time) *Pressure {
	first, quiet := -1, 0
	for i := len(evictions) - 1; i >= 0 && quiet < calm; i-- {
		if evictions[i] != nil && *evictions[i] > 0 {
			first, quiet = i, 0
		} else {
			quiet++
		}
	}
	if first < 0 {
		return nil
	}
	return &Pressure{
		Since: start.Add(time.Duration(first) * step), Earlier: first < calm,
		Before: share(hits[:first], misses[:first]), After: share(hits[first:], misses[first:]),
	}
}

// late is how many steps CloudWatch may be behind.
const late = 2

func latest(values []*float64) *float64 {
	for i := len(values) - 1; i >= max(0, len(values)-1-late); i-- {
		if values[i] != nil {
			return values[i]
		}
	}
	return nil
}

// Activity returns all numbers of a cache.
func (s *Service) Activity(ctx context.Context, stageID string, cache Measured) (Activity, error) {
	c, err := s.client(stageID)
	if err != nil {
		return Activity{}, err
	}
	queries := cache.queries()
	common := len(queries)
	places := cache.places()
	for _, p := range places {
		queries = append(queries, cache.nodeQueries(p)...)
	}
	start := latestStart()
	answers, err := metrics.Histories(ctx, c.cloudWatch, start, step, steps, queries)
	if err != nil {
		return Activity{}, err
	}
	a := Activity{Connections: make([]*float64, steps), Nodes: []NodeNumbers{}, Start: start, Step: int(step.Seconds())}
	var memory [][]*float64
	a.Numbers, memory = cache.newNumbers(answers[:common], start)
	answers = answers[common:]
	for i, p := range places {
		own := answers[:len(cache.nodeQueries(p))]
		answers = answers[len(own):]
		a.Connections = metrics.Add(a.Connections, own[0])
		if cache.Form != FormServerless {
			a.Nodes = append(a.Nodes, newNodeNumbers(cache.Nodes[i].Role, memory[i], own[1:]))
		}
	}
	return a, nil
}

// nodeQueries ask for the connections, and then for the load. Only the nodes of
// Valkey and Redis OSS know how far they are behind and whether they are a primary.
func (m Measured) nodeQueries(p place) []metrics.Query {
	all := []metrics.Query{query("CurrConnections", "Average", p...)}
	switch {
	case m.Form == FormServerless:
		return all
	case m.isMemcached():
		return append(all, query("CPUUtilization", "Average", p...))
	default:
		// A single thread does most of the work, so the load of the whole server says
		// little.
		return append(all, query("EngineCPUUtilization", "Average", p...), query("ReplicationLag", "Average", p...), query("IsMaster", "Minimum", p...))
	}
}

// newNodeNumbers takes the answers to nodeQueries without the connections. role is
// what the group says. That is up to date, while the numbers are some minutes old,
// so they only count if the group does not tell it.
func newNodeNumbers(role Role, memory []*float64, answers [][]*float64) NodeNumbers {
	n := NodeNumbers{Memory: latest(memory), CPU: latest(answers[0]), Role: role}
	if len(answers) == 1 {
		return n
	}
	if isPrimary := latest(answers[2]); role == "" && isPrimary != nil {
		n.Role = RoleReplica
		if *isPrimary > 0 {
			n.Role = RolePrimary
		}
	}
	if n.Role == RoleReplica {
		n.Lag = latest(answers[1])
	}
	return n
}
