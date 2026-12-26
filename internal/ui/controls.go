package ui

// MoveCursor moves a selection index up or down inside a single focused box.
func MoveCursor(current, delta, total int) int {
	if total <= 0 {
		return 0
	}
	next := current + delta
	if next < 0 {
		return 0
	}
	if next >= total {
		return total - 1
	}
	return next
}

// CycleFocus rotates focus across an ordered slice of panel names.
func CycleFocus(current string, panels []string) string {
	if len(panels) == 0 {
		return current
	}
	for i, p := range panels {
		if p == current {
			return panels[(i+1)%len(panels)]
		}
	}
	return panels[0]
}

// Panel lists for each screen
var (
	MainPanels     = []string{"table", "terminal"}
	SettingsPanels = []string{"settings_menu", "settings_content", "terminal"}
)
