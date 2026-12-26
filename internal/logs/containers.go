package logs

import "slices"

// maxRemembered limits the names per state machine.
const maxRemembered = 20

func containerKey(stageID, stateMachine string) string { return stageID + "|" + stateMachine }

// Containers returns the containers whose logs the user has chosen in the
// executions of a state machine, latest first. The steps may run different
// tasks, so the first one that a task has counts.
func (s *Service) Containers(stageID, stateMachine string) []string {
	return append([]string{}, s.containers.Get(containerKey(stageID, stateMachine))...)
}

// ChooseContainer remembers which of the offered containers the user has chosen.
// It is empty for all of them.
func (s *Service) ChooseContainer(stageID, stateMachine, chosen string, offered []string) error {
	names := slices.DeleteFunc(s.Containers(stageID, stateMachine), func(name string) bool {
		return name == chosen || slices.Contains(offered, name)
	})
	if chosen != "" {
		names = slices.Insert(names, 0, chosen)
	}
	return s.containers.Set(containerKey(stageID, stateMachine), names[:min(len(names), maxRemembered)])
}
