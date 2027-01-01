package apigateway

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/apigateway"
	resttypes "github.com/aws/aws-sdk-go-v2/service/apigateway/types"
	"github.com/aws/aws-sdk-go-v2/service/apigatewayv2"
	httptypes "github.com/aws/aws-sdk-go-v2/service/apigatewayv2/types"
)

// Stage is a stage of an API.
type Stage struct {
	API
	// Stage is empty if the API has none, so nobody can call it.
	Stage string `json:"stage"`
	// URL is the address from AWS, or empty if it is turned off.
	URL string `json:"url"`
	// Addresses are those with a domain of one's own, such as example.com/v1.
	Addresses []string `json:"addresses"`
	// Private is true if only a VPC can reach the API.
	Private bool `json:"private"`
	// SharedNumbers is true if CloudWatch does not tell the stage from one of another
	// REST API, because it only knows their names.
	SharedNumbers bool `json:"sharedNumbers"`
	// Error says why the stages of the API are missing.
	Error string `json:"error"`
}

// StageList is all stages of all APIs.
type StageList struct {
	Stages []Stage `json:"stages"`
	// AddressesError says why domains may be missing.
	AddressesError string `json:"addressesError"`
}

// Stages lists the stages of all APIs by the name of the API. An API without any
// has an entry, too.
func (s *Service) Stages(ctx context.Context, stageID string) (StageList, error) {
	c, err := s.client(stageID)
	if err != nil {
		return StageList{}, err
	}
	all, err := apis(ctx, c)
	if err != nil {
		return StageList{}, err
	}
	list := StageList{Stages: []Stage{}}
	domains, err := s.addressesOf(ctx, stageID, c, time.Now())
	if err != nil {
		list.AddressesError = err.Error()
	}
	byAPI := make([][]Stage, len(all))
	paced(ctx, len(all), func(i int) { byAPI[i] = stagesOf(ctx, c, all[i], domains) })
	if err := ctx.Err(); err != nil {
		return StageList{}, err
	}
	list.Stages = append(list.Stages, slices.Concat(byAPI...)...)
	markShared(list.Stages)
	return list, nil
}

func stagesOf(ctx context.Context, c clients, a api, domains addresses) []Stage {
	names, err := stageNames(ctx, c, a.API)
	switch {
	case isGone(err):
		return nil // since the APIs were listed
	case err != nil:
		stage := newStage(a, "", domains)
		stage.Error = err.Error()
		return []Stage{stage}
	case len(names) == 0:
		return []Stage{newStage(a, "", domains)}
	}
	slices.Sort(names)
	stages := make([]Stage, len(names))
	for i, name := range names {
		stages[i] = newStage(a, name, domains)
	}
	return stages
}

func newStage(a api, name string, domains addresses) Stage {
	found := domains[stageKey{a.ID, name}]
	if found == nil {
		found = []string{}
	}
	return Stage{API: a.API, Stage: name, URL: a.stageURL(name), Addresses: found, Private: a.private}
}

func isGone(err error) bool {
	var rest *resttypes.NotFoundException
	var http *httptypes.NotFoundException
	return errors.As(err, &rest) || errors.As(err, &http)
}

func stageNames(ctx context.Context, c clients, a API) ([]string, error) {
	var names []string
	if a.Kind == REST {
		all, err := restStages(ctx, c.rest, a.ID)
		for _, s := range all {
			names = append(names, aws.ToString(s.StageName))
		}
		return names, err
	}
	all, err := httpStages(ctx, c.http, a.ID)
	for _, s := range all {
		names = append(names, aws.ToString(s.StageName))
	}
	return names, err
}

func restStages(ctx context.Context, client restAPI, id string) ([]resttypes.Stage, error) {
	out, err := client.GetStages(ctx, &apigateway.GetStagesInput{RestApiId: &id})
	if err != nil {
		return nil, err
	}
	return out.Item, nil
}

func httpStages(ctx context.Context, client httpAPI, id string) ([]httptypes.Stage, error) {
	return every(func(token *string) ([]httptypes.Stage, *string, error) {
		out, err := client.GetStages(ctx, &apigatewayv2.GetStagesInput{ApiId: &id, NextToken: token})
		if err != nil {
			return nil, nil, err
		}
		return out.Items, out.NextToken, nil
	})
}

// markShared marks the stages that have the same numbers in CloudWatch.
func markShared(stages []Stage) {
	type key struct{ name, stage string }
	count := map[key]int{}
	for _, s := range stages {
		if s.Kind == REST {
			count[key{metricName(s.API), s.Stage}]++
		}
	}
	for i, s := range stages {
		stages[i].SharedNumbers = s.Kind == REST && s.Stage != "" && count[key{metricName(s.API), s.Stage}] > 1
	}
}

type stageKey struct{ api, stage string }

// addresses are the domains with paths that lead to a stage.
type addresses map[stageKey][]string

// addressesOf returns what was read after a point in time. If a domain cannot be
// read, it returns the others together with an error.
func (s *Service) addressesOf(ctx context.Context, stageID string, c clients, since time.Time) (addresses, error) {
	return s.addresses.Get(ctx, stageID, since, func() (addresses, error) { return readAddresses(ctx, c) })
}

// Forget drops the domains that were read, because the stages of the app have
// changed and may belong to other accounts now.
//
//wails:ignore
func (s *Service) Forget() { s.addresses.Forget() }

func readAddresses(ctx context.Context, c clients) (addresses, error) {
	domains, err := every(func(token *string) ([]httptypes.DomainName, *string, error) {
		out, err := c.http.GetDomainNames(ctx, &apigatewayv2.GetDomainNamesInput{NextToken: token})
		if err != nil {
			return nil, nil, err
		}
		return out.Items, out.NextToken, nil
	})
	if err != nil {
		return nil, err
	}
	mappings, errs := make([][]httptypes.ApiMapping, len(domains)), make([]error, len(domains))
	paced(ctx, len(domains), func(i int) { mappings[i], errs[i] = mappingsOf(ctx, c.http, domains[i].DomainName) })
	found := addresses{}
	for i, domain := range domains {
		for _, m := range mappings[i] {
			address := aws.ToString(domain.DomainName)
			if path := aws.ToString(m.ApiMappingKey); path != "" && path != "(none)" {
				address += "/" + path
			}
			key := stageKey{aws.ToString(m.ApiId), aws.ToString(m.Stage)}
			found[key] = append(found[key], address)
		}
	}
	for _, all := range found {
		slices.SortFunc(all, func(a, b string) int { return cmp.Or(cmp.Compare(len(a), len(b)), strings.Compare(a, b)) })
	}
	return found, cmp.Or(errors.Join(errs...), ctx.Err())
}

func mappingsOf(ctx context.Context, client httpAPI, domain *string) ([]httptypes.ApiMapping, error) {
	return every(func(token *string) ([]httptypes.ApiMapping, *string, error) {
		out, err := client.GetApiMappings(ctx, &apigatewayv2.GetApiMappingsInput{DomainName: domain, NextToken: token})
		if err != nil {
			return nil, nil, err
		}
		return out.Items, out.NextToken, nil
	})
}
