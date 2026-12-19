package app

import "github.com/egoist/mygo/ui/editor"

// A click in an editor or a diff only places the caret. Lighting every match of
// whatever it landed by, and filling the find bar with it, is for text the user
// selects.
func init() { editor.PlainCaret = true }
