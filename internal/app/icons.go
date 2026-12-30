package app

import (
	"regexp"

	"github.com/egoist/mygo/ui"
)

// The app's icons, parsed once. They are stroked rather than filled so a
// single definition follows whatever text color its button, row or badge
// gives it, in every theme.
var (
	// Actions.
	pushAllTagsIcon     = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M5 10V2.5M2.5 5 5 2.5 7.5 5M11 10V2.5M8.5 5 11 2.5 13.5 5M2.5 10.5v3h11v-3"/></svg>`))
	deleteRemoteTagIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M5 12H4a3 3 0 0 1-.4-6 4.5 4.5 0 0 1 8.5-1A3.5 3.5 0 0 1 13 12h-2M7 10l3 3M10 10l-3 3"/></svg>`))
	rebaseIcon          = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><circle cx="4" cy="3" r="1.5"/><circle cx="4" cy="13" r="1.5"/><circle cx="12" cy="13" r="1.5"/><path d="M4 4.5v7M5.5 3H9a3 3 0 0 1 3 3v3M10 7l2 2 2-2"/></svg>`))
	inboxIcon           = strokedIcon(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M1.8 8.5h3.4l1.2 2h3.2l1.2-2h3.4"/><path d="M4 3h8l2.2 5.5v3.3a1.2 1.2 0 0 1-1.2 1.2H3a1.2 1.2 0 0 1-1.2-1.2V8.5z"/></svg>`)
	mergeIcon           = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><circle cx="4" cy="3" r="1.5"/><circle cx="12" cy="3" r="1.5"/><circle cx="12" cy="13" r="1.5"/><path d="M12 4.5v7M4 4.5V6a4 4 0 0 0 4 4h4"/></svg>`))
	commitIcon          = strokedIcon(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M3 8.5 6.5 12 13 4.5"/></svg>`)
	// commandSuccessIcon is deliberately different from the ordinary commit
	// check: this circle-and-chevron matches the command log success icon.
	commandSuccessIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><circle cx="8" cy="8" r="6.5"/><path d="m6.25 5.25 3 2.75-3 2.75"/></svg>`))
	// Review is separate from Git state: eyes distinguish it from the checks
	// that stage or resolve a file.
	// menuCheckIcon marks a toggle that is on in a "⋯" menu.
	menuCheckIcon      = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="m3 8.4 3.2 3.2L13 4.8"/></svg>`))
	markReviewedIcon   = strokedIcon(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M1.5 8s2.4-4 6.5-4 6.5 4 6.5 4-2.4 4-6.5 4-6.5-4-6.5-4Z"/><circle cx="8" cy="8" r="2"/></svg>`)
	markUnreviewedIcon = strokedIcon(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M1.5 8s2.4-4 6.5-4 6.5 4 6.5 4-2.4 4-6.5 4-6.5-4-6.5-4Z"/><circle cx="8" cy="8" r="2"/><path d="m3 13 10-10"/></svg>`)
	refreshIcon        = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M13.5 8a5.5 5.5 0 1 1-1.8-4.1"/><path d="M13.5 1.8v3.4h-3.4"/></svg>`))
	stageIcon          = strokedIcon(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round"><path d="M8 3.5v9"/><path d="M3.5 8h9"/></svg>`)
	unstageIcon        = strokedIcon(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round"><path d="M3.5 8h9"/></svg>`)
	// stagedIcon and unstagedIcon tell of staging that was done, where a plus
	// and a minus would look like buttons that add and remove: a ticked box, and
	// a dashed box that is empty again.
	stagedIcon    = strokedIcon(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><rect x="2.2" y="2.2" width="11.6" height="11.6" rx="2.6"/><path d="m5.2 8.2 2 2 3.6-4.2"/></svg>`)
	unstagedIcon  = strokedIcon(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M2.2 5V4.8a2.6 2.6 0 0 1 2.6-2.6H5M11 2.2h.2a2.6 2.6 0 0 1 2.6 2.6V5M13.8 11v.2a2.6 2.6 0 0 1-2.6 2.6H11M5 13.8h-.2a2.6 2.6 0 0 1-2.6-2.6V11M7.4 2.2h1.2M7.4 13.8h1.2M2.2 7.4v1.2M13.8 7.4v1.2"/></svg>`)
	thumbUpIcon   = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M7 10v12"/><path d="M15 5.88 14 10h5.83a2 2 0 0 1 1.92 2.56l-2.33 8A2 2 0 0 1 17.5 22H4a2 2 0 0 1-2-2v-8a2 2 0 0 1 2-2h2.76a2 2 0 0 0 1.79-1.11L12 2a3.13 3.13 0 0 1 3 3.88Z"/></svg>`))
	thumbDownIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M17 14V2"/><path d="M9 18.12 10 14H4.17a2 2 0 0 1-1.92-2.56l2.33-8A2 2 0 0 1 6.5 2H20a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2h-2.76a2 2 0 0 0-1.79 1.11L12 22a3.13 3.13 0 0 1-3-3.88Z"/></svg>`))
	undoIcon      = strokedIcon(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M5.2 3.2 2.6 5.8l2.6 2.6"/><path d="M2.6 5.8h6.1a3.7 3.7 0 0 1 0 7.4H5.5"/></svg>`)
	redoIcon      = strokedIcon(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M10.8 3.2l2.6 2.6-2.6 2.6"/><path d="M13.4 5.8H7.3a3.7 3.7 0 0 0 0 7.4h3.2"/></svg>`)
	// conflictResetIcon is a circular arrow round a dot: back to the starting point.
	conflictResetIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M2.5 8a5.5 5.5 0 1 0 1.8-4.1"/><path d="M2.5 1.8v3.4h3.4"/><circle cx="8" cy="8" r="1.3" fill="currentColor" stroke="none"/></svg>`))
	revertIcon        = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M2.5 8a5.5 5.5 0 1 0 1.8-4.1"/><path d="M2.5 1.8v3.4h3.4"/></svg>`))
	// applyFileIcon lands a saved version on the working tree: an arrow down
	// onto a line, so it reads beside the discard arrow's undo circle.
	applyFileIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M8 2.8v7"/><path d="m4.4 6.4 3.6 3.6 3.6-3.6"/><path d="M3 13.2h10"/></svg>`))
	// layersIcon groups a list another way, and promptIcon is a prompt.
	layersIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M8 2 14 5 8 8 2 5z"/><path d="m2 8 6 3 6-3"/><path d="m2 11 6 3 6-3"/></svg>`))
	promptIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m3.5 5 3 3-3 3"/><path d="M8.5 11.5h4"/></svg>`))
	// gripIcon is the six dots something is dragged by.
	gripIcon   = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="currentColor"><circle cx="3.6" cy="5.8" r="1.15"/><circle cx="8" cy="5.8" r="1.15"/><circle cx="12.4" cy="5.8" r="1.15"/><circle cx="3.6" cy="10.2" r="1.15"/><circle cx="8" cy="10.2" r="1.15"/><circle cx="12.4" cy="10.2" r="1.15"/></svg>`))
	closeIcon  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round"><path d="m4 4 8 8"/><path d="m12 4-8 8"/></svg>`))
	searchIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round"><circle cx="7" cy="7" r="4.5"/><path d="m10.5 10.5 3 3"/></svg>`))
	filterIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M2 3.5h12"/><path d="M4.2 8h7.6"/><path d="M6.2 12.5h3.6"/></svg>`))
	// sortAscendingIcon and sortDescendingIcon are the column-sort pair: a
	// stem with an arrowhead and three bars that grow or shrink, so the glyph says
	// which way the list runs without leaning on a bare arrow.
	sortAscendingIcon  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M4 13V3"/><path d="m1.8 5.2 2.2-2.2 2.2 2.2"/><path d="M8.5 3.5h2.5M8.5 7h4M8.5 10.5h5.5"/></svg>`))
	sortDescendingIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M4 3v10"/><path d="m1.8 10.8 2.2 2.2 2.2-2.2"/><path d="M8.5 3.5h5.5M8.5 7h4M8.5 10.5h2.5"/></svg>`))
	// blameIcon is git blame's own picture: commit nodes joined by a branch
	// line, so it reads as "who changed this" rather than a user account.
	blameIcon  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><circle cx="4.5" cy="3.6" r="1.7"/><circle cx="4.5" cy="12.4" r="1.7"/><circle cx="11.6" cy="6.2" r="1.7"/><path d="M4.5 5.3v5.4"/><path d="M4.5 10.7c0-2.6 7.1-1.2 7.1-2.8"/></svg>`))
	personIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><circle cx="8" cy="5.5" r="2.8"/><path d="M2.8 13.5c.5-2.5 2.6-4 5.2-4s4.7 1.5 5.2 4"/></svg>`))
	// pullRequestIcon is two branch nodes with an arrow into the target node,
	// the sign GitHub and GitLab use for a pull or merge request.
	pullRequestIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><circle cx="4" cy="3.5" r="1.7"/><circle cx="4" cy="12.5" r="1.7"/><circle cx="12" cy="12.5" r="1.7"/><path d="M4 5.2v5.6M12 10.8V6.5a2 2 0 0 0-2-2H8.5M10 2.5 8 4.5l2 2"/></svg>`))
	eyeIcon         = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M1.5 8s2.4-4.5 6.5-4.5S14.5 8 14.5 8 12.1 12.5 8 12.5 1.5 8 1.5 8z"/><circle cx="8" cy="8" r="2"/></svg>`))
	mailIcon        = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><rect x="2" y="3.5" width="12" height="9" rx="1.5"/><path d="m2.5 4.5 5.5 4 5.5-4"/></svg>`))
	noneIcon        = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><circle cx="8" cy="8" r="5.5"/><path d="M4.1 11.9l7.8-7.8"/></svg>`))
	mailOffIcon     = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><rect x="2" y="3.5" width="12" height="9" rx="1.5"/><path d="m2.5 4.5 5.5 4 5.5-4"/><path d="M2.5 13.5l11-11"/></svg>`))
	eyeOffIcon      = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M1.5 8s2.4-4.5 6.5-4.5S14.5 8 14.5 8 12.1 12.5 8 12.5 1.5 8 1.5 8z"/><circle cx="8" cy="8" r="2"/><path d="M2.5 13.5l11-11"/></svg>`))
	copyIcon        = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><rect x="5.5" y="5.5" width="8" height="8" rx="1.4"/><path d="M10.5 5.5v-2c0-.55-.45-1-1-1h-6c-.55 0-1 .45-1 1v6c0 .55.45 1 1 1h2"/></svg>`))
	zenIcon         = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M2.5 6V3.5a1 1 0 0 1 1-1H6"/><path d="M10 2.5h2.5a1 1 0 0 1 1 1V6"/><path d="M13.5 10v2.5a1 1 0 0 1-1 1H10"/><path d="M6 13.5H3.5a1 1 0 0 1-1-1V10"/><circle cx="8" cy="8" r="1.4"/></svg>`))
	// clearViewIcon is a landscape: only the background of Home stays.
	clearViewIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><circle cx="11.2" cy="4.6" r="1.7"/><path d="M1.5 13 6 5.8 10.5 13z"/><path d="m9.1 10.7 2-2.9 3.4 5.2h-4"/></svg>`))
	expandIcon    = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M9.5 2.5h4v4"/><path d="M6.5 13.5h-4v-4"/><path d="M13.5 2.5 9 7"/><path d="M2.5 13.5 7 9"/></svg>`))
	shrinkIcon    = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M9 3v4h4"/><path d="M7 13V9H3"/><path d="M13.5 2.5 9 7"/><path d="M2.5 13.5 7 9"/></svg>`))
	// widenIcon and narrowIcon are the buttons that give a panel more room
	// and take it back: the maximize button and the Markdown preview's edit and
	// back buttons. They are Lucide's unfold-horizontal and fold-horizontal.
	widenIcon       = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M16 12h6"/><path d="M8 12H2"/><path d="M12 2v2"/><path d="M12 8v2"/><path d="M12 14v2"/><path d="M12 20v2"/><path d="m19 15 3-3-3-3"/><path d="m5 9-3 3 3 3"/></svg>`))
	narrowIcon      = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M2 12h6"/><path d="M22 12h-6"/><path d="M12 15v2"/><path d="M12 7v2"/><path d="M12 3v2"/><path d="M12 19v2"/><path d="m19 9-3 3 3 3"/><path d="m5 15 3-3-3-3"/></svg>`))
	softResetIcon   = strokedIcon(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M2.5 8h9"/><path d="m6.5 4.5-4 3.5 4 3.5"/><circle cx="13" cy="8" r="1.4"/></svg>`)
	mixedResetIcon  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M2.5 8h8"/><path d="m6.5 4.5-4 3.5 4 3.5"/><path d="M12 4.5h2"/><path d="M11 8h3"/><path d="M12 11.5h2"/></svg>`))
	hardResetIcon   = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M2.5 4v8"/><path d="M12.5 8H5"/><path d="m8.5 4.5-3.5 3.5 3.5 3.5"/><path d="M12.5 4v8"/></svg>`))
	cherryPickIcon  = strokedIcon(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><circle cx="5" cy="11.5" r="2.2"/><circle cx="11" cy="11.5" r="2.2"/><path d="M5 9.3C5 6 7 4 10 3"/><path d="M11 9.3C11 6.5 12 5 13.5 4"/></svg>`)
	conflictIcon    = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M8 2.2 14.4 13H1.6z"/><path d="M8 6.2v3"/><circle cx="8" cy="11.2" r=".7" fill="currentColor" stroke="none"/></svg>`))
	useCurrentIcon  = strokedIcon(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M13.5 3.5H2.5"/><path d="M13 8H3"/><path d="m6.5 4.5-4 3.5 4 3.5"/></svg>`)
	useIncomingIcon = strokedIcon(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M2.5 3.5h11"/><path d="M13 8H3"/><path d="m9.5 4.5 4 3.5-4 3.5"/></svg>`)
	// chevronUpIcon and chevronDownIcon step the conflict resolver between
	// the conflicts of the file it is resolving.
	chevronUpIcon    = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="m4 10 4-4 4 4"/></svg>`))
	chevronDownIcon  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="m4 6 4 4 4-4"/></svg>`))
	chevronLeftIcon  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="m10 4-4 4 4 4"/></svg>`))
	chevronRightIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="m6 4 4 4-4 4"/></svg>`))
	// trashAllIcon is the bin with a cross: everything, not one store.
	trashAllIcon     = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M2.5 4h11"/><path d="M6 4V2.8c0-.4.3-.8.8-.8h2.4c.5 0 .8.4.8.8V4"/><path d="M3.8 4l.6 8.6c0 .8.7 1.4 1.4 1.4h4.4c.8 0 1.4-.6 1.4-1.4L12.2 4"/><path d="M6.6 6.8l2.8 4.2"/><path d="M9.4 6.8 6.6 11"/></svg>`))
	trashIcon        = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M2.5 4.5h11"/><path d="M5.5 4.5V3.2c0-.4.3-.7.7-.7h3.6c.4 0 .7.3.7.7v1.3"/><path d="m4.2 4.5.6 8.2c.05.6.55 1.05 1.15 1.05h4.1c.6 0 1.1-.45 1.15-1.05l.6-8.2"/><path d="M6.5 7.2v3.8"/><path d="M9.5 7.2v3.8"/></svg>`))
	clearHistoryIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M2.2 3.5h11.6M2.2 7.5h6M2.2 11.5h4.2m4-2.1 3.5 3.5m0-3.5-3.5 3.5"/></svg>`))
	lockIcon         = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="7" width="10" height="7" rx="1.5"/><path d="M5.5 7V4.8a2.5 2.5 0 0 1 5 0V7"/><path d="M8 10v1.5"/></svg>`))
	unlockIcon       = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="7" width="10" height="7" rx="1.5"/><path d="M5.5 7V4.8a2.5 2.5 0 0 1 4.7-1.2"/><path d="M8 10v1.5"/></svg>`))
	gitInitIcon      = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M7.1 1.9 14.1 8.9a1.4 1.4 0 0 1 0 2l-3.2 3.2a1.4 1.4 0 0 1-2 0L1.9 7.1a1.4 1.4 0 0 1 0-2L5.1 1.9a1.4 1.4 0 0 1 2 0z"/><circle cx="5.6" cy="5.4" r="1"/><circle cx="9.6" cy="9.4" r="1"/><path d="M6.3 6.1l2.6 2.6"/></svg>`))
	diskIcon         = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M2.2 9.6 4 3.6c.15-.5.6-.85 1.1-.85h5.8c.5 0 .95.35 1.1.85l1.8 6"/><rect x="2.2" y="9.6" width="11.6" height="3.6" rx="1.2"/><circle cx="11.2" cy="11.4" r=".6" fill="currentColor" stroke="none"/><path d="M4.6 11.4h3"/></svg>`))
	initRepoIcon     = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M1.75 4.25c0-.55.45-1 1-1h3l1.5 1.6h6c.55 0 1 .45 1 1v6.9c0 .55-.45 1-1 1h-10.5c-.55 0-1-.45-1-1z"/><path d="M8 7.4v3.6"/><path d="M6.2 9.2h3.6"/></svg>`))
	editIcon         = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M9.6 2.9l3.5 3.5"/><path d="M11.2 1.3a1.5 1.5 0 0 1 2.1 0l1.4 1.4a1.5 1.5 0 0 1 0 2.1L5.6 13.9l-4 1 1-4z"/></svg>`))

	// Repository and navigation.
	folderIcon     = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M1.75 4.25c0-.55.45-1 1-1h3l1.5 1.6h6c.55 0 1 .45 1 1v6.9c0 .55-.45 1-1 1h-10.5c-.55 0-1-.45-1-1z"/></svg>`))
	folderOpenIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M1.75 12.5V4.25c0-.55.45-1 1-1h3l1.5 1.6h5c.55 0 1 .45 1 1v1.4"/><path d="m1.75 12.5 1.6-5.1c.12-.4.49-.65.9-.65h9.4c.62 0 1.05.6.88 1.2l-1.3 4.6c-.13.44-.53.73-.98.73H2.55c-.44 0-.8-.36-.8-.78z"/></svg>`))
	// The shortcut list's sections for the start page, the repository's
	// workspace as a whole, and its changes.
	homeIcon         = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M2 7.5 8 2.5l6 5"/><path d="M3.5 6.5V13c0 .28.22.5.5.5h2.5V10h3v3.5H12c.28 0 .5-.22.5-.5V6.5"/></svg>`))
	workspaceIcon    = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><rect x="2" y="2.5" width="5" height="11" rx="1"/><rect x="9" y="2.5" width="5" height="4.5" rx="1"/><rect x="9" y="9" width="5" height="4.5" rx="1"/></svg>`))
	changesIcon      = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M9.5 1.75h-5a1 1 0 0 0-1 1v10.5a1 1 0 0 0 1 1h7a1 1 0 0 0 1-1v-8.5z"/><path d="M9.5 1.75v3h3"/><path d="M8 6.75v3"/><path d="M6.5 8.25h3"/><path d="M6.5 12h3"/></svg>`))
	moveWorktreeIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M1.75 12.5V4.25c0-.55.45-1 1-1h3l1.5 1.6h5c.55 0 1 .45 1 1v6.65c0 .55-.45 1-1 1h-9.5c-.55 0-1-.45-1-1z"/><path d="M7 8.5h5"/><path d="m10 6.5 2 2-2 2"/></svg>`))
	openRepoIcon     = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M3 2.5h6.5L13 6v7.5H3z"/><path d="M9.5 2.5V6H13"/><path d="M6 8.5h4"/><path d="m8.5 6.5 2 2-2 2"/></svg>`))
	// openInTabIcon is a browser-tab shape with a commit dot: it opens inside the
	// app, so it has no outbound arrow like externalLinkIcon.
	openInTabIcon    = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="48" height="48" viewBox="10 11 28 28" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"><path d="M13 19v-2a3 3 0 0 1 3-3h5a3 3 0 0 1 3 3v2h8a3 3 0 0 1 3 3v9a3 3 0 0 1-3 3H16a3 3 0 0 1-3-3z"/><path d="M17.5 27H21M27 27h3.5"/><circle cx="24" cy="27" r="3"/></svg>`))
	externalLinkIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M9 2.5h4.5V7"/><path d="m13.5 2.5-6 6"/><path d="M11.5 8.5v4c0 .55-.45 1-1 1h-7c-.55 0-1-.45-1-1v-7c0-.55.45-1 1-1h4"/></svg>`))
	// backIcon leads the workspace header: the way out of a repository,
	// at the edge the eye looks to for going back.
	backIcon            = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M13 8H3"/><path d="m7.5 3.5-4.5 4.5 4.5 4.5"/></svg>`))
	trophyIcon          = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="currentColor"><path d="M4 2h8v1h2.5v2.2a3 3 0 0 1-2.8 3 4 4 0 0 1-2.9 2.7V12h2.2v2H5v-2h2.2v-1.1a4 4 0 0 1-2.9-2.7 3 3 0 0 1-2.8-3V3H4V2zM3 4.5v.7a1.5 1.5 0 0 0 1 1.4V4.500H3zm9 0v2.100a1.5 1.5 0 0 0 1-1.400v-.700h-1z"/></svg>`))
	contributorListIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="currentColor"><rect x="2" y="2.6" width="3" height="2.4" rx=".8"/><rect x="6.6" y="3" width="7.4" height="1.6" rx=".8"/><rect x="2" y="6.8" width="3" height="2.4" rx=".8"/><rect x="6.6" y="7.2" width="7.4" height="1.6" rx=".8"/><rect x="2" y="11" width="3" height="2.4" rx=".8"/><rect x="6.6" y="11.4" width="7.4" height="1.6" rx=".8"/></svg>`))
	heatGridIcon        = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="currentColor"><rect x="2" y="2" width="3.4" height="3.4" rx=".8"/><rect x="6.3" y="2" width="3.4" height="3.4" rx=".8"/><rect x="10.6" y="2" width="3.4" height="3.4" rx=".8"/><rect x="2" y="6.3" width="3.4" height="3.4" rx=".8"/><rect x="6.3" y="6.3" width="3.4" height="3.4" rx=".8"/><rect x="10.6" y="6.3" width="3.4" height="3.4" rx=".8"/><rect x="2" y="10.6" width="3.4" height="3.4" rx=".8"/><rect x="6.3" y="10.6" width="3.4" height="3.4" rx=".8"/></svg>`))
	barChartIcon        = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round"><path d="M3.5 13.5V8.5M8 13.5V3M12.5 13.5v-6"/></svg>`))
	pieChartIcon        = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><circle cx="8" cy="8" r="5.5"/><path d="M8 2.5V8h5.5"/></svg>`))
	lineChartIcon       = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M2 13.5h12"/><path d="M2.5 10.5l3-3.5 3 2 4.5-5.5"/></svg>`))
	historyIcon         = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><circle cx="8" cy="8" r="5.75"/><path d="M8 4.5V8l2.5 1.5"/></svg>`))
	// commitNodeIcon is one commit on its line, for the plain commit list beside
	// the graph.
	commitNodeIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><circle cx="8" cy="8" r="2.5"/><path d="M8 1.5v4M8 10.5v4"/></svg>`))
	graphIcon      = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><circle cx="4" cy="4" r="1.6"/><circle cx="4" cy="12" r="1.6"/><circle cx="12" cy="8" r="1.6"/><path d="M4 5.6v4.8"/><path d="M5.5 5.3 10.5 7.3"/><path d="M5.5 10.7 10.5 8.7"/></svg>`))
	branchesIcon   = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><circle cx="4.5" cy="3.5" r="1.6"/><circle cx="4.5" cy="12.5" r="1.6"/><circle cx="11.5" cy="6" r="1.6"/><path d="M4.5 5.1v5.8"/><path d="M11.5 7.6c0 2.3-2 3-5 3.2"/></svg>`))
	remotesIcon    = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M4.5 12.5h7a2.5 2.5 0 0 0 .4-4.97A4 4 0 0 0 4.2 6.6a3 3 0 0 0 .3 5.9z"/><path d="M8 7.5v4"/><path d="m6.5 10 1.5 1.5 1.5-1.5"/></svg>`))
	containerIcon  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.3" stroke-linecap="round" stroke-linejoin="round"><path d="M8 1.8 14 4.9v6.2l-6 3.1-6-3.1V4.9z"/><path d="M2 4.9 8 8l6-3.1M8 8v6.2"/></svg>`))
	stashIcon      = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><rect x="2" y="3" width="12" height="3.2" rx="1"/><path d="M3 6.2v6.3c0 .55.45 1 1 1h8c.55 0 1-.45 1-1V6.2"/><path d="M6.2 8.8h3.6"/></svg>`))
	// languageIcon is a globe, for the choice of a language.
	languageIcon   = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.3" stroke-linecap="round" stroke-linejoin="round"><circle cx="8" cy="8" r="6.2"/><path d="M1.8 8h12.4"/><path d="M8 1.8c1.8 1.7 2.7 3.8 2.7 6.2S9.800 12.500 8 14.200C6.200 12.500 5.300 10.400 5.300 8S6.200 3.500 8 1.800z"/></svg>`))
	tagsIcon       = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M2 2h5.4l6.3 6.3a1.4 1.4 0 0 1 0 2L10 14a1.4 1.4 0 0 1-2 0L2 7.4z"/><circle cx="5" cy="5" r="1"/></svg>`))
	worktreesIcon  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="m8 1.8 5.5 3L8 7.8 2.5 4.8z"/><path d="m2.5 7.8 5.5 3 5.5-3"/><path d="m2.5 10.8 5.5 3 5.5-3"/></svg>`))
	submodulesIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="m8 1.8 5.5 3v6.4L8 14.2l-5.5-3V4.8z"/><path d="m2.5 4.8 5.5 3 5.5-3"/><path d="M8 7.8v6.4"/></svg>`))
	reflogIcon     = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M2.5 5.5A6 6 0 1 1 2 9"/><path d="M2.2 2.2v3.5h3.5"/><path d="M8 5.5V8l2 1.3"/></svg>`))
	branchIcon     = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><circle cx="5" cy="3" r="1.5"/><circle cx="5" cy="13" r="1.5"/><circle cx="11" cy="6" r="1.5"/><path d="M5 4.5v7"/><path d="M11 7.5c0 2.5-2 3.2-6 3.4"/></svg>`))
	// arrowUpIcon and arrowDownIcon say how far a branch leads or trails the
	// branch it tracks, beside the commit count they stand for.
	arrowUpIcon   = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M8 13.2V2.8"/><path d="m4.4 6.4 3.6-3.6 3.6 3.6"/></svg>`))
	arrowDownIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M8 2.8v10.4"/><path d="m4.4 9.6 3.6 3.6 3.6-3.6"/></svg>`))

	// Sync.
	// fetchIcon is a cloud with an arrow down through its base: what the remotes
	// have comes down. cloudSyncIcon, the cloud with turning arrows, is for the
	// actions that sync both ways.
	fetchIcon     = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M6 9.4H4.2A2.4 2.4 0 0 1 4.9 4.7 3.2 3.2 0 0 1 11.1 4.7 2.4 2.4 0 0 1 11.8 9.4H10"/><path d="M8 6.6v5.4"/><path d="M5.5 12.1 8 14.7l2.5-2.6z" fill="currentColor" stroke-width=".8"/></svg>`))
	cloudSyncIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M4.5 12.25h7a2.5 2.5 0 0 0 .4-4.97A4 4 0 0 0 4.2 6.35a3 3 0 0 0 .3 5.9z"/><path d="M9.6 8.2a1.7 1.7 0 0 0-3 -.5"/><path d="M6.6 6.9v.9h.9"/><path d="M6.4 10.1a1.7 1.7 0 0 0 3-.5"/><path d="M9.4 11.4v-.9h-.9"/></svg>`))
	pullIcon      = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="6" cy="6" r="2.5"/><circle cx="6" cy="18" r="2.5"/><path d="M6 8.5v7"/><path d="M18 3v10"/><path d="M14.5 9.5L18 13l3.5-3.5"/><circle cx="18" cy="17" r="2.5"/><path d="M18 14.5V13"/></svg>`))
	pushIcon      = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="6" cy="6" r="2.5"/><circle cx="6" cy="18" r="2.5"/><path d="M6 8.5v7"/><path d="M18 14V4"/><path d="M14.5 7.5L18 4l3.5 3.5"/><circle cx="18" cy="18" r="2.5"/><path d="M18 15.5V14"/></svg>`))
	continueIcon  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><circle cx="8" cy="8" r="5.75"/><path d="m6.5 5.5 4 2.5-4 2.5z"/></svg>`))
	abortIcon     = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><circle cx="8" cy="8" r="5.75"/><path d="m5 5 6 6"/></svg>`))
	skipIcon      = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="m3 4 4 4-4 4m5-8 4 4-4 4"/></svg>`))

	// Preferences and layout.
	// settingsIcon is a gear, not a brightness glyph: the sun and moon are
	// the theme toggle's own icons, so the two controls are never confused.
	settingsIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 0 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 0 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 0 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 0 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 0 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 0 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 0 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 0 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z"/></svg>`))
	// sunIcon and moonIcon are the theme toggle: a sun while the light theme
	// is in use, a moon while the dark one is.
	sunIcon   = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="4"/><path d="M12 2v2"/><path d="M12 20v2"/><path d="m4.93 4.93 1.41 1.41"/><path d="m17.66 17.66 1.41 1.41"/><path d="M2 12h2"/><path d="M20 12h2"/><path d="m6.34 17.66-1.41 1.41"/><path d="m19.07 4.93-1.41 1.41"/></svg>`))
	moonIcon  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M21 12.79A9 9 0 1 1 11.21 3 7 7 0 0 0 21 12.79z"/></svg>`))
	themeIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M8 1.8a6.2 6.2 0 1 0 0 12.4c.9 0 1.3-.6 1.3-1.3 0-.8-.7-1.1-.7-1.9 0-.8.7-1.4 1.6-1.4h1.3c1.5 0 2.5-1.1 2.5-2.6C14 4.1 11.4 1.8 8 1.8z"/><circle cx="5" cy="6" r=".8" fill="currentColor" stroke="none"/><circle cx="8" cy="4.5" r=".8" fill="currentColor" stroke="none"/><circle cx="11" cy="6" r=".8" fill="currentColor" stroke="none"/></svg>`))
	// cardPanelIcon is a folder with what changed in it. It opens the panel, so
	// it is not a window with a side pane: those fold one away.
	cardPanelIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M1.75 12.25v-8.5a1 1 0 0 1 1-1h3.4l1.5 1.75h5.6a1 1 0 0 1 1 1v6.75a1 1 0 0 1-1 1H2.75a1 1 0 0 1-1-1z"/><path d="M8 6.4v3M6.5 7.9h3M6.5 11.1h3"/></svg>`))
	// layoutIcon is a window split into a sidebar and panes.
	layoutIcon             = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><rect x="1.75" y="2.25" width="12.5" height="11.5" rx="1.5"/><path d="M6 2.25v11.5"/><path d="M6 7h8.25"/></svg>`))
	fontIcon               = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M3 3.5h10"/><path d="M8 3.5v9"/><path d="M5.5 12.5h5"/></svg>`))
	terminalIcon           = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><rect x="1.75" y="2.75" width="12.5" height="10.5" rx="2"/><path d="M4.5 6.5 6.5 8l-2 1.5"/><path d="M8 10h3"/></svg>`))
	terminalDockIconBottom = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4"><rect x="2.5" y="2.5" width="11" height="11" rx="1.4"/><path d="M3.5 9.5h9v3h-9z" fill="currentColor" stroke="none"/></svg>`))
	terminalDockIconLeft   = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4"><rect x="2.5" y="2.5" width="11" height="11" rx="1.4"/><path d="M3.5 3.5h4v9h-4z" fill="currentColor" stroke="none"/></svg>`))
	terminalDockIconRight  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4"><rect x="2.5" y="2.5" width="11" height="11" rx="1.4"/><path d="M8.5 3.5h4v9h-4z" fill="currentColor" stroke="none"/></svg>`))
	terminalDockIconTop    = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4"><rect x="2.5" y="2.5" width="11" height="11" rx="1.4"/><path d="M3.5 3.5h9v4h-9z" fill="currentColor" stroke="none"/></svg>`))
	commandIcon            = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="m8.7 1-5.7 8h4.4L6.3 15l6.7-9Z"/></svg>`))
	splitIcon              = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><rect x="2.5" y="2.5" width="11" height="11" rx="1.4"/><path d="M8 2.5v11"/></svg>`))
	// The preview of a document: a page with its heading boxed.
	markdownPreviewIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.3" stroke-linecap="round" stroke-linejoin="round"><rect x="1.75" y="1.75" width="12.5" height="12.5" rx="2.2"/><rect x="4.25" y="4.5" width="7.5" height="2.5" rx=".6"/><path d="M4.5 10.75h3"/><circle cx="10.75" cy="10.75" r="1.1"/></svg>`))
	// markdownEditIcon widens the preview into an editor.
	markdownEditIcon = widenIcon
	// markdownFoldIcon goes back to the preview beside the source.
	markdownFoldIcon = splitIcon
	splitBelowIcon   = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><rect x="2.5" y="2.5" width="11" height="11" rx="1.4"/><path d="M2.5 8h11"/></svg>`))
	stackedPanesIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><rect x="2.5" y="2.5" width="11" height="11" rx="1.4"/><path d="M2.5 8.5h11"/></svg>`))
	diffUnifiedIcon  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round"><path d="M2.5 4h11"/><path d="M2.5 8h7"/><path d="M2.5 12h11"/></svg>`))
	diffSplitIcon    = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round"><rect x="1.75" y="2.75" width="5.5" height="10.5" rx="1.2"/><rect x="8.75" y="2.75" width="5.5" height="10.5" rx="1.2"/></svg>`))
	// diffConnectorsIcon: two columns joined by a band.
	diffConnectorsIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M1.5 3v4M14.5 5v6M1.5 7C8 7 8 5 14.5 5M1.5 3c6.5 0 6.5 2 13 2" /><path d="M1.5 12h3M11.5 12h3"/></svg>`))
	// diffMovedLinesIcon: a line leaving one place and arriving at another.
	diffMovedLinesIcon    = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M2 3.5h5M2 12.5h5M9 12.5h5"/><path d="M5 6.5 8 8l3-4.5M9 3.5h2.5V6"/></svg>`))
	diffFoldFunctionsIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="m2.5 2.6 2 1.9-2 1.9M2.5 9.6l2 1.9-2 1.9M7.5 4.5h6M7.5 11.5h6"/></svg>`))
	// wholeFileIcon unfolds a file: arrows leaving a dashed line up and down.
	wholeFileIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M2 8h2M7 8h2M12 8h2"/><path d="M8 5.5v-4M5.75 3.75 8 1.5l2.25 2.25"/><path d="M8 10.5v4M5.75 12.25 8 14.5l2.25-2.25"/></svg>`))
	diffWrapIcon  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M2.5 3.5h11"/><path d="M2.5 8h11"/><path d="M2.5 12.5h5.5"/><path d="m10.5 10.5-2 2 2 2"/></svg>`))
	// diffWhitespaceIcon hides whitespace-only changes: dotted space with a slash.
	diffWhitespaceIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><circle cx="3.5" cy="8" r=".8" fill="currentColor" stroke="none"/><circle cx="8" cy="8" r=".8" fill="currentColor" stroke="none"/><circle cx="12.5" cy="8" r=".8" fill="currentColor" stroke="none"/><path d="m3 13 10-10"/></svg>`))
	compareIcon        = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M3 5h10"/><path d="m10 2 3 3-3 3"/><path d="M13 11H3"/><path d="m6 8-3 3 3 3"/></svg>`))
	compareParentIcon  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M5.5 13V3"/><path d="m2.5 6 3-3 3 3"/><path d="M10.5 3v10"/><path d="m7.5 10 3 3 3-3"/></svg>`))
	swapIcon           = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M2.5 5h11"/><path d="m11 2.5 2.5 2.5-2.5 2.5"/><path d="M13.5 11h-11"/><path d="m5 8.5-2.5 2.5L5 13.5"/></svg>`))
	// replaceAllIcon gives the bulk replacement action a stable icon-only
	// identity; keep it independent of any text width or translation.
	replaceAllIcon = swapIcon
	// Pane controls show the left pane's actual state rather than an arrow:
	// two readable panes when expanded, a narrow rail when collapsed.
	paneExpandedIcon  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round"><rect x="1.75" y="2.75" width="12.5" height="10.5" rx="1.1"/><path d="M6.25 2.75v10.5"/></svg>`))
	paneCollapsedIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round"><rect x="1.75" y="2.75" width="12.5" height="10.5" rx="1.1"/><path d="M4.25 2.75v10.5"/></svg>`))
	// selectLinesIcon starts the mode that picks a range of lines: a
	// bracket holding the rows it will span, which the mode then stages as
	// one patch.
	// hunkModeIcon enters the mode that shows the hunk actions: one block
	// of a diff, set off between its neighbours.
	hunkModeIcon    = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M2.5 3h11"/><rect x="3" y="5.8" width="10" height="4.4" rx="1.1"/><path d="M2.5 13h11"/></svg>`))
	selectLinesIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M4.2 2.6H2.6v10.8h1.6"/><path d="M7.2 4.2h6.2"/><path d="M7.2 8h6.2"/><path d="M7.2 11.8h6.2"/></svg>`))
	// selectCommitsIcon toggles the checkboxes used to choose several commits.
	selectCommitsIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="m2.5 4 1.2 1.2L6 2.8"/><path d="M8.5 4h5"/><path d="m2.5 11 1.2 1.2L6 9.8"/><path d="M8.5 11h5"/></svg>`))
	// The four icons of moving data, one meaning each. Download and upload are
	// about a network: an arrow to or from a line. Export and import are about
	// files: an arrow out of or into a tray.
	//
	// downloadIcon fetches something from a remote: clone, install, update.
	downloadIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M8 2.5v8"/><path d="m4.8 7.5 3.2 3.2 3.2-3.2"/><path d="M3 13.5h10"/></svg>`))
	// uploadIcon sends something to a remote.
	uploadIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M3 2.5h10"/><path d="M8 13.5v-8"/><path d="m4.8 8.5 3.2-3.2 3.2 3.2"/></svg>`))
	// exportIcon writes something out of the app to a file.
	exportIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M8 9.8V2.6"/><path d="m4.8 5.7 3.2-3.1 3.2 3.1"/><path d="M2.9 11.4v1.3c0 .6.5 1.1 1.1 1.1h8c.6 0 1.1-.5 1.1-1.1v-1.3"/></svg>`))
	// importIcon brings a file into the app.
	importIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M8 2.6v7.2"/><path d="m4.8 6.7 3.2 3.1 3.2-3.1"/><path d="M2.9 11.4v1.3c0 .6.5 1.1 1.1 1.1h8c.6 0 1.1-.5 1.1-1.1v-1.3"/></svg>`))
	// updateIcon heads the settings' Updates group: an arrow rising in a
	// circle, kept apart from the download icon.
	updateIcon    = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><circle cx="8" cy="8" r="5.9"/><path d="M8 11.2V5"/><path d="m5.5 7.5 2.5-2.5 2.5 2.5"/></svg>`))
	newWindowIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M5.75 2.75h6.9c.55 0 1 .45 1 1v6.9"/><rect x="1.75" y="5.75" width="8.5" height="8.5" rx="1.3"/></svg>`))
	// The window's own controls, which the app draws now that the system's
	// are hidden: a line, a frame, two frames for the restored size, and
	// arrows outwards for full screen.
	minimizeIcon       = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round"><path d="M3.5 8h9"/></svg>`))
	maximizeIcon       = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="3" width="10" height="10" rx="1.4"/></svg>`))
	restoreIcon        = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><rect x="2.5" y="5.5" width="8" height="8" rx="1.2"/><path d="M5.5 5.5v-1c0-.55.45-1 1-1h6c.55 0 1 .45 1 1v6c0 .55-.45 1-1 1h-1"/></svg>`))
	fullscreenIcon     = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M2.5 6V2.5H6"/><path d="M10 2.5h3.5V6"/><path d="M13.5 10v3.5H10"/><path d="M6 13.5H2.5V10"/></svg>`))
	exitFullscreenIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M6 2.5V6H2.5"/><path d="M10 2.5V6h3.5"/><path d="M13.5 10H10v3.5"/><path d="M2.5 10H6v3.5"/></svg>`))
	// plusIcon opens another tab; pinIcon marks a tab kept in place.
	plusIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round"><path d="M8 3.2v9.6"/><path d="M3.2 8h9.6"/></svg>`))
	// switchIcon exposes enabled state as a compact track and thumb. The
	// toggle button's checked color and background complete the affordance.
	switchIcon   = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="18" height="18" viewBox="0 0 18 18" fill="none" stroke="currentColor" stroke-width="1.4"><rect x="2" y="5" width="14" height="8" rx="4"/><circle cx="6" cy="9" r="2" fill="currentColor" stroke="none"/></svg>`))
	switchOnIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="18" height="18" viewBox="0 0 18 18" fill="none" stroke="currentColor" stroke-width="1.4"><rect x="2" y="5" width="14" height="8" rx="4"/><circle cx="12" cy="9" r="2" fill="currentColor" stroke="none"/></svg>`))
	pinIcon      = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M5 1.8h6"/><path d="M6 1.8v4.3L3.8 8.7v1.4h8.4V8.7L10 6.1V1.8"/><path d="M8 10.1v4.1"/></svg>`))
	// moreIcon gathers what is not a repository command into one menu.
	moreIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="currentColor"><circle cx="3.5" cy="8" r="1.25"/><circle cx="8" cy="8" r="1.25"/><circle cx="12.5" cy="8" r="1.25"/></svg>`))
	// keyboardIcon opens the shortcut reference: every gesture the app
	// answers to, with the choice to switch them off.
	keyboardIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><rect x="1.4" y="3.6" width="13.2" height="8.8" rx="1.5"/><path d="M4.2 6.1h.01"/><path d="M6.5 6.1h.01"/><path d="M8.8 6.1h.01"/><path d="M11.1 6.1h.01"/><path d="M4.2 8.2h.01"/><path d="M6.5 8.2h.01"/><path d="M8.8 8.2h.01"/><path d="M11.1 8.2h.01"/><path d="M5 10.3h6"/></svg>`))
	// languageServerOnlineIcon is a compact server mark. Its color
	// carries running, starting and error states without a persistent text label.
	languageServerOnlineIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.3" stroke-linecap="round" stroke-linejoin="round"><rect x="1.5" y="2" width="11" height="4" rx="1.2"/><rect x="1.5" y="8" width="11" height="4" rx="1.2"/><path d="M4 4h.01M4 10h.01"/><circle cx="12.2" cy="12.2" r="2.2" fill="currentColor" stroke="none"/></svg>`))
	// logIcon leads the command log: code over the lines it printed.
	logIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 800 800" fill="none" stroke="currentColor" stroke-width="75" stroke-linecap="round" stroke-linejoin="round"><path d="M237.5 87.5 137.5 175l100 87.5M387.5 87.5l100 87.5-100 87.5M137.5 412.5h525M137.5 562.5h525M137.5 712.5h325"/></svg>`))
	// infoIcon marks a compact hover target for optional explanatory text.
	errorIcon   = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><circle cx="8" cy="8" r="5.9"/><path d="M5.9 5.9l4.2 4.2M10.1 5.9l-4.2 4.2"/></svg>`))
	warningIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M8 2.2L14.3 13H1.7z"/><path d="M8 6.5v3"/><circle cx="8" cy="11.2" r=".7" fill="currentColor" stroke="none"/></svg>`))
	hintIcon    = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M6.2 12.4h3.6M6.8 14.2h2.4"/><path d="M8 1.8a4.2 4.2 0 0 0-2.4 7.6c.4.4.6.8.6 1.3v.3h3.6v-.3c0-.5.2-.9.6-1.3A4.2 4.2 0 0 0 8 1.8z"/></svg>`))
	infoIcon    = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><circle cx="8" cy="8" r="5.9"/><path d="M8 7.2v4.1"/><circle cx="8" cy="4.9" r=".75" fill="currentColor" stroke="none"/></svg>`))
	// questionIcon marks a confirmation that only changes history.
	compassIcon  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><circle cx="8" cy="8" r="6.1"/><path d="M10.8 5.2 9.4 9.4 5.2 10.8 6.6 6.6z"/></svg>`))
	questionIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><circle cx="8" cy="8" r="5.9"/><path d="M6.2 6.3a1.9 1.9 0 1 1 2.5 1.8c-.5.2-.7.6-.7 1.1v.3"/><circle cx="8" cy="11.3" r=".7" fill="currentColor" stroke="none"/></svg>`))
	appIcon      = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="345 325 340 340" fill="none" stroke="currentColor" stroke-width="36" stroke-linecap="round" stroke-linejoin="round"><circle cx="440" cy="380" r="36"/><circle cx="590" cy="400" r="36"/><circle cx="440" cy="610" r="36"/><path d="M440 416V574"/><path d="M440 560C440 480 590 500 590 436"/></svg>`))

	// File types. A changed file wears the glyph of its family, colored for
	// its language, so a row reads as code, data, docs, or an image before
	// the path is read. The colors are mid tones that hold up in both the
	// light and the dark theme.
	fileIcon        = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M3.5 1.8h6L13 5.3v8.9H3.5z"/><path d="M9.5 1.8v3.5H13"/></svg>`))
	fileCodeIcon    = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="m6 3.5-3 4.5 3 4.5"/><path d="m10 3.5 3 4.5-3 4.5"/></svg>`))
	newFileIcon     = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M3.5 2h5.5L12 5v6.5H3.5z"/><path d="M9 2v3h3"/><path d="M12.5 10v4M10.5 12h4"/></svg>`))
	newFolderIcon   = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M1.75 4.25c0-.55.45-1 1-1h3l1.5 1.6h5.5c.55 0 1 .45 1 1v6.9c0 .55-.45 1-1 1h-10c-.55 0-1-.45-1-1z"/><path d="M7.75 7v4M5.75 9h4"/></svg>`))
	fileBracesIcon  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M6.4 2.4c-1.6 0-2.1 1-2.1 2.2v1c0 .9-.5 1.4-1.3 1.6.8.2 1.3.7 1.3 1.6v1c0 1.2.5 2.2 2.1 2.2"/><path d="M9.6 2.4c1.6 0 2.1 1 2.1 2.2v1c0 .9.5 1.4 1.3 1.6-.8.2-1.3.7-1.3 1.6v1c0 1.2-.5 2.2-2.1 2.2"/></svg>`))
	fileDocIcon     = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M3.5 1.8h6L13 5.3v8.9H3.5z"/><path d="M9.5 1.8v3.5H13"/><path d="M5.6 8.2h5.8"/><path d="M5.6 10.7h4.2"/></svg>`))
	fileImageIcon   = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><rect x="1.75" y="2.5" width="12.5" height="11" rx="1.5"/><circle cx="5.8" cy="6.3" r="1.1"/><path d="m2.4 11.4 3.4-3.1 2.4 2 2.6-3.3 3 4"/></svg>`))
	fileArchiveIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><rect x="2" y="5" width="12" height="8.5" rx="1.2"/><path d="M5.5 5V3.4c0-.5.4-.9.9-.9h3.2c.5 0 .9.4.9.9V5"/><path d="M2 8.2h12"/></svg>`))
	fileBinaryIcon  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.3" stroke-linecap="round" stroke-linejoin="round"><rect x="4.5" y="4.5" width="7" height="7" rx="1.2"/><path d="M6.5 2v2.5M9.5 2v2.5M6.5 11.5V14M9.5 11.5V14M2 6.5h2.5M2 9.5h2.5M11.5 6.5H14M11.5 9.5H14"/></svg>`))
	fileDBIcon      = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><ellipse cx="8" cy="3.8" rx="5" ry="1.9"/><path d="M3 3.8v8.4c0 1.05 2.24 1.9 5 1.9s5-.85 5-1.9V3.8"/><path d="M3 8c0 1.05 2.24 1.9 5 1.9S13 9.05 13 8"/></svg>`))
	fileStyleIcon   = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round"><path d="M6.2 2.6 4.9 13.4"/><path d="M11.1 2.6 9.8 13.4"/><path d="M2.4 6h11.2"/><path d="M1.9 10h11.2"/></svg>`))
	fileLockIcon    = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><rect x="3.4" y="7" width="9.2" height="7" rx="1.4"/><path d="M5.5 7V5a2.5 2.5 0 0 1 5 0v2"/><circle cx="8" cy="10.6" r=".9" fill="currentColor" stroke="none"/></svg>`))
)

func terminalDockIcon(dock string) *ui.SVG {
	switch normalizeTerminalDock(dock) {
	case terminalDockLeft:
		return terminalDockIconLeft
	case terminalDockRight:
		return terminalDockIconRight
	case terminalDockTop:
		return terminalDockIconTop
	default:
		return terminalDockIconBottom
	}
}

// sectionIcons are the icons of the workspace sidebar, in the order of
// workspaceSections.
var sectionIcons = []*ui.SVG{
	fileCodeIcon,
	changesIcon,
	historyIcon,
	graphIcon,
	branchesIcon,
	stashIcon,
	tagsIcon,
	worktreesIcon,
	submodulesIcon,
	reflogIcon,
	compareIcon,
	workspaceOverviewIcon,
	pullRequestIcon,
	issueIcon,
	terminalIcon,
	softResetIcon,
	actionsIcon,
	releasesIcon,
}

// workbenchIcon is a table whose second and third rows are indented under the
// first: the Workbench's list of repositories and what each holds.
var workbenchIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><rect x="1.5" y="2" width="13" height="12" rx="1.6"/><path d="M1.5 5.6h13"/><path d="M4 8.4h8"/><path d="M6 11h6"/><path d="M4.6 8.6v2.4h.9"/></svg>`))

var actionsIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linejoin="round"><circle cx="8" cy="8" r="6.3"/><path d="M6.6 5.3 10.7 8l-4.1 2.7z" fill="currentColor" stroke="none"/></svg>`))

var releasesIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linejoin="round"><path d="M2.2 8.3V2.4h5.9l5.7 5.7-5.7 5.7z"/><circle cx="5.2" cy="5.4" r="1" fill="currentColor" stroke="none"/></svg>`))

var workspaceOverviewIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.3" stroke-linejoin="round"><rect x="1.5" y="1.5" width="5" height="5" rx=".7"/><rect x="9.5" y="1.5" width="5" height="5" rx=".7"/><rect x="1.5" y="9.5" width="5" height="5" rx=".7"/><rect x="9.5" y="9.5" width="5" height="5" rx=".7"/></svg>`))

// githubIcon and gitlabIcon are the hosting providers' marks, for the provider
// choices.
var githubIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="currentColor"><path d="M8 0C3.58 0 0 3.58 0 8c0 3.54 2.29 6.53 5.47 7.59.4.07.55-.17.55-.38 0-.19-.01-.82-.01-1.49-2.01.37-2.53-.49-2.69-.94-.09-.23-.48-.94-.82-1.13-.28-.15-.68-.52-.01-.53.63-.01 1.08.58 1.23.82.72 1.21 1.87.87 2.33.66.07-.52.28-.87.51-1.07-1.78-.2-3.64-.89-3.64-3.95 0-.87.31-1.59.82-2.15-.08-.2-.36-1.02.08-2.12 0 0 .67-.21 2.2.82.64-.18 1.32-.27 2-.27.68 0 1.36.09 2 .27 1.53-1.04 2.2-.82 2.2-.82.44 1.1.16 1.92.08 2.12.51.56.82 1.27.82 2.15 0 3.07-1.87 3.75-3.65 3.95.29.25.54.73.54 1.48 0 1.07-.01 1.93-.01 2.2 0 .21.15.46.55.38A8.013 8.013 0 0016 8c0-4.42-3.58-8-8-8z"/></svg>`))

var gitlabIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linejoin="round"><path d="M8 14.3 1.6 9.6 3 3l2.3 4.2h5.4L13 3l1.4 6.6L8 14.3z"/></svg>`))

// gitIcon is Git's own mark: a diamond holding a branch, for actions that are
// about the Git host in general rather than one provider.
var gitIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M8 1.3 14.7 8 8 14.7 1.3 8z"/><path d="M6.4 5.3v5.4M6.4 5.6l3.4 2.6"/><circle cx="6.4" cy="5.3" r="1" fill="currentColor"/><circle cx="6.4" cy="10.7" r="1" fill="currentColor"/><circle cx="9.9" cy="8.3" r="1" fill="currentColor"/></svg>`))

// bitbucketIcon is a bucket seen from the side, the outline the service uses.
var bitbucketIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linejoin="round"><path d="M1.8 2.3h12.4l-1.9 11.4H3.7z"/><path d="M6.1 6.4h3.8l-.6 3.4H6.7z"/></svg>`))

// giteaIcon is a tea cup with its handle, the mark Gitea and Forgejo grew from.
var giteaIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M2 5.2h9.2v4.3a3.6 3.6 0 0 1-3.6 3.6H5.6A3.6 3.6 0 0 1 2 9.5z"/><path d="M11.2 6.2h1.2a1.7 1.7 0 0 1 0 3.4h-1.4"/><path d="M5 1.8v1.4M8.2 1.8v1.4"/></svg>`))

// gerritIcon is a document with a review tick, rather than a pull-request arrow.
var gerritIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M4 1.5h5l3 3V14H4zM9 1.5v3h3M6 8l1.4 1.4L10.8 6"/><path d="M6 12h4"/></svg>`))

func hostingProviderIcon(name string) *ui.SVG {
	switch name {
	case "GitHub":
		return githubIcon
	case "Bitbucket":
		return bitbucketIcon
	case "Gitea":
		return giteaIcon
	case "Gerrit":
		return gerritIcon
	}
	return gitlabIcon
}

// checkCircleIcon is a tick in a ring, for an approval.
var checkCircleIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><circle cx="8" cy="8" r="6.3"/><path d="M5.2 8.3l2 2 3.6-4.2"/></svg>`))

// plugIcon stands for testing a connection: a plug being seated.
var plugIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" stroke-linejoin="round"><path d="M6 1.8v3M10 1.8v3"/><path d="M4 4.8h8v2.4a4 4 0 0 1-8 0z"/><path d="M8 11.2v3"/></svg>`))

// boldIcons are the glyphs that list rows draw bare on a colored fill, with a
// heavier line than the framed buttons of a toolbar need.
var boldIcons = map[*ui.SVG]*ui.SVG{}

var strokeWidthPattern = regexp.MustCompile(`stroke-width="[0-9.]+"`)

// strokedIcon parses an icon that has a bold face too.
func strokedIcon(source string) *ui.SVG {
	icon := ui.MustParseSVG([]byte(source))
	boldIcons[icon] = ui.MustParseSVG([]byte(strokeWidthPattern.ReplaceAllString(source, `stroke-width="2.1"`)))
	return icon
}

// boldIcon is the icon's bold face, or the icon where it has none.
func boldIcon(icon *ui.SVG) *ui.SVG {
	if bold := boldIcons[icon]; bold != nil {
		return bold
	}
	return icon
}
