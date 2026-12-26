package logs

import (
	"errors"
	"slices"
	"testing"
)

// newStageFixture has its logs in the region of the stage.
func newStageFixture() (*Service, *fakeLogs) {
	f := &fakeLogs{}
	return &Service{client: func(stageID, region string) (api, error) {
		if stageID != "dev" || region != "" {
			return nil, errors.New("wrong stage or region")
		}
		return f, nil
	}}, f
}

func TestGroups(t *testing.T) {
	s, f := newStageFixture()
	groups, err := s.Groups(t.Context(), "dev")
	if want := []Group{{Name: "/ecs/A"}, {"/ecs/b", 7, 30}}; err != nil || !slices.Equal(groups, want) {
		t.Errorf("Groups = %+v, %v", groups, err)
	}
	f.err = errors.New("denied")
	if _, err := s.Groups(t.Context(), "dev"); err == nil {
		t.Error("an error must not look like a stage without logs")
	}
}

func TestStreams(t *testing.T) {
	s, _ := newStageFixture()
	first, err := s.Streams(t.Context(), "dev", "/ecs/b", "")
	if err != nil || first.Next != "2" || first.Streams[0].Name != "ecs/app/2" || first.Streams[0].Last.Unix() != 2 {
		t.Fatalf("first page = %+v, %v", first, err)
	}
	second, err := s.Streams(t.Context(), "dev", "/ecs/b", first.Next)
	if err != nil || second.Next != "" || second.Streams[0].Last != nil {
		t.Errorf("second page = %+v, %v", second, err)
	}
}
