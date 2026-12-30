// Package space is the effect Space, a flight through the stars or a sky that drifts. All of it is in space.go, which is
// also an example for the user's own effects.
package space

import (
	_ "embed"

	"github.com/FleetingEcho/lazygitGo/internal/app/effects/draw"
)

//go:embed space.go
var source string

// Source is the effect's code, as a program of its own.
func Source() string { return draw.Alone(source, "space") }

// Pictures are those the effect has painted, each after the ones it shows.
func Pictures() []*draw.Picture { return []*draw.Picture{sky} }
