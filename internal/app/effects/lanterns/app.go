// Package lanterns is the effect Sky lanterns. All of it is in lanterns.go, which is
// also an example for the user's own effects.
package lanterns

import (
	_ "embed"

	"github.com/FleetingEcho/lazygitGo/internal/app/effects/draw"
)

//go:embed lanterns.go
var source string

// Source is the effect's code, as a program of its own.
func Source() string { return draw.Alone(source, "lanterns") }
