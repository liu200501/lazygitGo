package app

import "github.com/egoist/mygo/ui"

// descriptionIcon is a magnifying glass over three dots: read the rest of the
// text, not maximize the panel.
var descriptionIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><circle cx="6.8" cy="6.8" r="5.3"/><path d="m10.7 10.7 3.8 3.8"/><path d="M4.4 6.8h.01M6.8 6.8h.01M9.2 6.8h.01"/></svg>`))

// conflictMarkIcon and pinMarkIcon are the branch rows' marks, drawn heavier
// than their toolbar versions so they read at the end of a line.
var (
	conflictMarkIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M8 2.2 14.4 13H1.6z"/><path d="M8 6.2v3"/><circle cx="8" cy="11.2" r=".9" fill="currentColor" stroke="none"/></svg>`))
	pinMarkIcon      = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M5 1.8h6"/><path d="M6 1.8v4.3L3.8 8.7v1.4h8.4V8.7L10 6.1V1.8"/><path d="M8 10.1v4.1"/></svg>`))
)
