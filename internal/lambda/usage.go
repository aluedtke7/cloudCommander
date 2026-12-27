package lambda

import (
	"context"
	"time"
)

// Usage is what the list shows about a function besides its numbers. It takes
// several calls, so the list only asks for the functions the user can see.
type Usage struct {
	Triggers []Trigger `json:"triggers"`
	// Memory is the most that one of the latest invocations has used in MB, or 0
	// if there was none in the last day.
	Memory int `json:"memory"`
	// The errors say why parts are missing.
	TriggersError string `json:"triggersError"`
	MemoryError   string `json:"memoryError"`
}

// usageLifetime is how long a usage is shown before it is read again.
const usageLifetime = 5 * time.Minute

// usagePages is how many pages of a log a row of the list is worth.
const usagePages = 2

type cachedUsage struct {
	usage Usage
	read  time.Time
}

// Usage returns the usage of a function. It may be some minutes old.
func (s *Service) Usage(ctx context.Context, stageID string, function Function) (Usage, error) {
	key := stageID + "|" + function.ARN // a stage may lead to another account later
	s.mu.Lock()
	known, ok := s.usages[key]
	s.mu.Unlock()
	if ok && time.Since(known.read) < usageLifetime {
		return known.usage, nil
	}
	c, err := s.client(stageID)
	if err != nil {
		return Usage{}, err
	}
	var u Usage
	aliases, err := aliases(ctx, c.lambda, function.Name)
	if err == nil {
		u.Triggers, err = triggers(ctx, c.lambda, function.Name, aliases)
	}
	if err != nil {
		u.TriggersError = err.Error()
	}
	now := time.Now()
	latest, err := s.findInvocations(ctx, c.logs, function.Name, function.LogGroup, now.Add(-day), now, usagePages)
	if err != nil {
		u.MemoryError = err.Error()
	}
	for _, i := range latest.Invocations {
		u.Memory = max(u.Memory, i.MemoryUsed)
	}
	if ctx.Err() != nil {
		return Usage{}, ctx.Err()
	}
	if u.TriggersError == "" && u.MemoryError == "" {
		s.mu.Lock()
		s.usages[key] = cachedUsage{u, now}
		s.mu.Unlock()
	}
	return u, nil
}
