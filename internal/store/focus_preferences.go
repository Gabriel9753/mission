package store

import "slices"

type FocusModule struct {
	ID      string `json:"id"`
	Visible bool   `json:"visible"`
}

var focusModuleIDs = [...]string{"notes", "audio", "pomodoro", "checklist", "capture"}

func ValidFocusModules(modules []FocusModule) bool {
	if len(modules) != len(focusModuleIDs) {
		return false
	}
	seen := make(map[string]bool, len(modules))
	for _, module := range modules {
		if seen[module.ID] || !slices.Contains(focusModuleIDs[:], module.ID) {
			return false
		}
		seen[module.ID] = true
	}
	return true
}
