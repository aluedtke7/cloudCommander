package catalog

import "slices"

// Favourite is a resource the user wants to have at hand.
type Favourite struct {
	StageID  string   `json:"stageId"`
	Resource Resource `json:"resource"`
}

// favouritesKey is the only one in the file.
const favouritesKey = "favourites"

// Favourites returns the favourites in the order the user has added them.
func (s *Service) Favourites() []Favourite {
	return slices.Clone(s.favourites.Get(favouritesKey))
}

// SetFavourite adds a favourite or removes it.
func (s *Service) SetFavourite(favourite Favourite, on bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := slices.DeleteFunc(s.Favourites(), func(f Favourite) bool { return f == favourite })
	if on {
		next = append(next, favourite)
	}
	if err := s.favourites.Set(favouritesKey, next); err != nil {
		return err
	}
	s.changed(next)
	return nil
}
