// Package medieval is the effect Medieval country. All of it is in medieval.go, which is
// also an example for the user's own effects.
package medieval

import (
	_ "embed"

	"github.com/FleetingEcho/lazygitGo/internal/app/effects/draw"
)

//go:embed medieval.go
var source string

// Source is the effect's code, as a program of its own.
func Source() string { return draw.Alone(source, "medieval") }

// Pictures are those the effect has painted, each after the ones it shows.
func Pictures() []*draw.Picture { return []*draw.Picture{ground, figures} }
