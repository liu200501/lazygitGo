package app

import "github.com/egoist/mygo/ui"

// hookIcon is a shield with a check: a push that passes its hooks.
var hookIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M8 1.6 2.6 3.6v4c0 3.1 2.3 5.5 5.4 6.8 3.1-1.3 5.4-3.7 5.4-6.8v-4z"/><path d="m5.6 8.1 1.7 1.7 3.1-3.3"/></svg>`))

// playIcon is a triangle pointing right: run this hook now.
var playIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M4.6 2.8v10.4l8.4-5.2z"/></svg>`))

// sparkIcon is a large and a small sparkle: the prompt for an AI.
var sparkIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M6.5 2.5c.5 2.9 1.6 4 4.5 4.5-2.9.5-4 1.6-4.5 4.5C6 8.6 4.9 7.5 2 7c2.9-.5 4-1.6 4.5-4.5z"/><path d="M12 10.5c.2 1 .6 1.4 1.5 1.5-.9.2-1.3.6-1.5 1.5-.2-.9-.6-1.3-1.5-1.5.9-.1 1.3-.5 1.5-1.5z"/></svg>`))

// formatIcon is the sign of a formatter: lines of different lengths laid out
// in rows, as Prettier's mark draws them.
var formatIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round"><path d="M2 3h6M10.5 3H14M2 6h2.5M6.5 6H12M2 9h4M8 9h2M12 9h2M2 12h7M11 12h3"/></svg>`))
