package catalog

import "slices"

// Favourite is a resource the user wants to have at hand.
type Favourite struct {
	StageID  string   `json:"stageId"`
	Resource Resource `json:"resource"`
}

// isSame ignores the name, because that of an EC2 instance can change.
func (f Favourite) isSame(other Favourite) bool {
	return f.StageID == other.StageID && f.Resource.Kind == other.Resource.Kind && f.Resource.ID == other.Resource.ID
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
	next := slices.DeleteFunc(s.Favourites(), favourite.isSame)
	if on {
		next = append(next, favourite)
	}
	if err := s.favourites.Set(favouritesKey, next); err != nil {
		return err
	}
	s.changed(next)
	return nil
}
