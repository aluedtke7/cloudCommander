package ecr

import "slices"

// Trait is something about a repository that needs attention.
type Trait string

const (
	// TraitVulnerable marks critical or high findings in the newest image.
	TraitVulnerable Trait = "vulnerable"
	// TraitBehind marks that a stage runs an older image than another one.
	TraitBehind Trait = "behind"
	// TraitUnused marks that no stage runs an image.
	TraitUnused Trait = "unused"
)

// ImageKind selects images.
type ImageKind string

const (
	ImagesAll      ImageKind = "all"  // without what is only attached to them
	ImagesUsed     ImageKind = "used" // by one of the stages
	ImagesUntagged ImageKind = "untagged"
	ImagesAttached ImageKind = "attached"
)

// Filter is what the user wants to see of the repositories of a stage.
type Filter struct {
	// Traits is empty for all.
	Traits []Trait `json:"traits"`
	// Search is a part of the name or of a tag of the newest image.
	Search string `json:"search"`
	// Images applies to the view of a repository.
	Images ImageKind `json:"images"`
}

func (f Filter) normalised() Filter {
	traits := []Trait{}
	for _, trait := range []Trait{TraitBehind, TraitVulnerable, TraitUnused} {
		if slices.Contains(f.Traits, trait) {
			traits = append(traits, trait)
		}
	}
	if !slices.Contains([]ImageKind{ImagesUsed, ImagesUntagged, ImagesAttached}, f.Images) {
		f.Images = ImagesAll
	}
	f.Traits = traits
	return f
}

// Filter returns the filter the user last chose in a stage.
func (s *Service) Filter(stageID string) Filter { return s.filters.Get(stageID).normalised() }

// SaveFilter remembers a filter.
func (s *Service) SaveFilter(stageID string, filter Filter) error {
	return s.filters.Set(stageID, filter.normalised())
}
