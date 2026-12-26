package ui

import (
	"fmt"

	"github.com/charmbracelet/lipgloss"
)

const (
	AppName    = "PLAN-B"
	AppVersion = "v0.1"
	AppTagline = "Planet VE"
)

// Core palette (clean, eye-strain-free dark theme)
var (
	ColorCyan   = lipgloss.Color("39")
	ColorBright = lipgloss.Color("51")
	ColorBlue   = lipgloss.Color("69")
	ColorDim    = lipgloss.Color("240")
	ColorGreen  = lipgloss.Color("42")
	ColorRed    = lipgloss.Color("196")
	ColorAmber  = lipgloss.Color("214")
	ColorText   = lipgloss.Color("252")
)

// Reusable styles
var (
	HeaderStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(ColorBright).
			Padding(0, 1)

	TextStyle = lipgloss.NewStyle().
			Foreground(ColorText)

	DimTextStyle = lipgloss.NewStyle().
			Foreground(ColorDim)

	EchoStyle = lipgloss.NewStyle().
			Foreground(ColorCyan).
			Bold(true)

	SuccessStyle = lipgloss.NewStyle().
			Foreground(ColorGreen)

	ErrorStyle = lipgloss.NewStyle().
			Foreground(ColorRed)

	WarnStyle = lipgloss.NewStyle().
			Foreground(ColorAmber)

	FooterStyle = lipgloss.NewStyle().
			Foreground(ColorDim).
			Padding(0, 1)
)

// BorderColor returns the highlighted cyan border when focused, dim otherwise.
func BorderColor(focused bool) lipgloss.Color {
	if focused {
		return ColorCyan
	}
	return ColorDim
}

// RenderToggleBox draws a clean, reusable [ ON | OFF ] or [ YES | NO ] selector.
func RenderToggleBox(active bool, onLabel, offLabel string) string {
	onStyle := lipgloss.NewStyle().Foreground(ColorDim)
	offStyle := lipgloss.NewStyle().Foreground(ColorDim)

	if active {
		onStyle = lipgloss.NewStyle().Foreground(ColorGreen).Bold(true)
	} else {
		offStyle = lipgloss.NewStyle().Foreground(ColorRed).Bold(true)
	}

	return fmt.Sprintf("[ %s | %s ]", onStyle.Render(onLabel), offStyle.Render(offLabel))
}
