package agents

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
)

// The rules that tell what an agent is doing are herdr's
// (https://github.com/herdrdev/herdr, Apache License 2.0, herdr/LICENSE), and
// this file does what its src/detect/manifest.rs does with them, rewritten in
// Go.
// scripts/herdr-rules.py takes over a later version, which running apps then get
// from the repository (TakeRules).
//
//go:embed herdr/rules.json
var herdrRules []byte

// gate holds when all of it does: every text and pattern, every gate of All,
// one of Any and none of Not.
type gate struct {
	All       []gate   `json:"all"`
	Any       []gate   `json:"any"`
	Not       []gate   `json:"not"`
	Contains  []string `json:"contains"`
	Regex     []string `json:"regex"`
	LineRegex []string `json:"line_regex"`

	regex, lineRegex []*regexp.Regexp
}

type rule struct {
	gate
	ID             string `json:"id"`
	State          string `json:"state"`
	Priority       int    `json:"priority"`
	Region         string `json:"region"`
	VisibleIdle    bool   `json:"visible_idle"`
	VisibleBlocker bool   `json:"visible_blocker"`
	VisibleWorking bool   `json:"visible_working"`
	Skip           bool   `json:"skip_state_update"`
}

// ruleSet is one agent's. Its patterns are made when the agent is first met.
type ruleSet struct {
	ID      string `json:"id"`
	Version string `json:"version"`
	Rules   []rule `json:"rules"`

	once sync.Once
	err  error
}

var shippedRules = sync.OnceValue(func() map[string]*ruleSet {
	var file struct {
		Agents []*ruleSet `json:"agents"`
	}
	sets := map[string]*ruleSet{}
	if json.Unmarshal(herdrRules, &file) != nil {
		return sets
	}
	for _, set := range file.Agents {
		sets[set.ID] = set
	}
	return sets
})

// laterRules are the sets of TakeRules, nil before.
var laterRules atomic.Pointer[map[string]*ruleSet]

func ruleSets() map[string]*ruleSet {
	if later := laterRules.Load(); later != nil {
		return *later
	}
	return shippedRules()
}

// MaxRules bounds a file of rules, in bytes.
const MaxRules = 4 << 20

// TakeRules has a later file of rules take effect, in the form of
// herdr/rules.json, for the agents of which it has a later version than what came
// with the app. A set with anything in it that is not known here is left out, as
// it would be misread. It says of how many agents it took them; an error is for a
// file that is none.
func TakeRules(data []byte) (int, error) {
	var file struct {
		Agents []json.RawMessage `json:"agents"`
	}
	if len(data) > MaxRules {
		return 0, errors.New("the rules are too long")
	}
	if err := json.Unmarshal(data, &file); err != nil {
		return 0, err
	}
	if len(file.Agents) == 0 {
		return 0, errors.New("the file has no rules")
	}
	sets, taken := maps.Clone(shippedRules()), 0
	for _, one := range file.Agents {
		set := &ruleSet{}
		decoder := json.NewDecoder(bytes.NewReader(one))
		decoder.DisallowUnknownFields()
		if decoder.Decode(set) != nil || len(set.Rules) == 0 || !knownRules(set.Rules) || set.compile() != nil {
			continue
		}
		if now := sets[set.ID]; now == nil && known[set.ID].ID != set.ID || now != nil && !laterVersion(set.Version, now.Version) {
			continue
		}
		sets[set.ID] = set
		taken++
	}
	laterRules.Store(&sets)
	return taken, nil
}

// knownRules says every state and region of the rules is one that is known here.
func knownRules(rules []rule) bool {
	return !slices.ContainsFunc(rules, func(r rule) bool {
		switch r.State {
		case "idle", "working", "blocked", "unknown", "":
		default:
			return true
		}
		name := strings.TrimSpace(r.Region)
		if kind, count, ok := strings.Cut(strings.TrimSuffix(name, ")"), "("); ok {
			_, err := strconv.Atoi(count)
			return err != nil || !slices.Contains(countedRegions, kind)
		}
		return !slices.Contains(namedRegions, name)
	})
}

// laterVersion compares versions such as "2026.10.11.1".
func laterVersion(a, b string) bool {
	number := func(text string) int { n, _ := strconv.Atoi(text); return n }
	as, bs := strings.Split(a, "."), strings.Split(b, ".")
	for i := range max(len(as), len(bs)) {
		var x, y int
		if i < len(as) {
			x = number(as[i])
		}
		if i < len(bs) {
			y = number(bs[i])
		}
		if x != y {
			return x > y
		}
	}
	return false
}

// The regions that region knows.
var (
	namedRegions = []string{"", "whole_recent", "osc_title", "osc_progress", "after_last_prompt_marker", "before_current_prompt_marker",
		"whole_recent_without_current_prompt_marker", "prompt_box_body", "above_prompt_box", "last_non_empty_above_prompt_box", "after_last_horizontal_rule"}
	countedRegions = []string{"bottom_lines", "bottom_non_empty_lines", "top_non_empty_lines"}
)

func (set *ruleSet) compile() error {
	set.once.Do(func() {
		for i := range set.Rules {
			if set.err = set.Rules[i].compile(); set.err != nil {
				return
			}
		}
	})
	return set.err
}

func (g *gate) compile() error {
	for i, text := range g.Contains {
		g.Contains[i] = strings.ToLower(text)
	}
	for _, list := range [...]struct {
		from []string
		to   *[]*regexp.Regexp
	}{{g.Regex, &g.regex}, {g.LineRegex, &g.lineRegex}} {
		for _, pattern := range list.from {
			compiled, err := regexp.Compile(goPattern(pattern))
			if err != nil {
				return err
			}
			*list.to = append(*list.to, compiled)
		}
	}
	for _, gates := range [...][]gate{g.All, g.Any, g.Not} {
		for i := range gates {
			if err := gates[i].compile(); err != nil {
				return err
			}
		}
	}
	return nil
}

// goPattern writes a pattern of Rust's regex crate for Go: there \s, \d and \w
// go by Unicode, a character may be \u2801, and the flag x lets a pattern have
// blanks in it that mean nothing.
func goPattern(pattern string) string {
	pattern = strings.TrimSpace(pattern)
	spaced := false
	if rest, ok := strings.CutPrefix(pattern, "(?imx)"); ok {
		pattern, spaced = "(?im)"+rest, true
	}
	classes := map[byte]string{'s': `\s\p{Z}`, 'd': `\p{Nd}`, 'w': `\p{L}\p{M}\p{Nd}\p{Pc}`}
	var out strings.Builder
	inClass := false
	for i := 0; i < len(pattern); i++ {
		c := pattern[i]
		switch {
		case c == '\\' && i+1 < len(pattern):
			i++
			next := pattern[i]
			class, known := classes[next]
			switch {
			case known && inClass:
				out.WriteString(class)
			case known:
				out.WriteString("[" + class + "]")
			case next == 'S' && !inClass:
				out.WriteString(`[^\s\p{Z}]`)
			case next == 'u' && i+1 < len(pattern) && pattern[i+1] == '{':
				out.WriteString(`\x`)
			case next == 'u' && i+4 < len(pattern):
				out.WriteString(`\x{` + pattern[i+1:i+5] + `}`)
				i += 4
			case next == 'p' && strings.HasPrefix(pattern[i:], "p{Alphabetic}"):
				if inClass {
					out.WriteString(`\p{L}\p{Nl}`)
				} else {
					out.WriteString(`[\p{L}\p{Nl}]`)
				}
				i += len("{Alphabetic}")
			default:
				out.WriteByte('\\')
				out.WriteByte(next)
			}
		case spaced && !inClass && (c == ' ' || c == '\t' || c == '\n' || c == '\r'):
		default:
			if c == '[' && !inClass {
				inClass = true
			} else if c == ']' {
				inClass = false
			}
			out.WriteByte(c)
		}
	}
	return out.String()
}

// textLines are the lines of a text without their ends; the end of the last
// one starts no other.
func textLines(text string) []string {
	if text == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(text, "\n"), "\n")
}

func (g *gate) holds(text, lower string) bool {
	for _, part := range g.Contains {
		if !strings.Contains(lower, part) {
			return false
		}
	}
	for _, pattern := range g.regex {
		if !pattern.MatchString(text) {
			return false
		}
	}
	for _, pattern := range g.lineRegex {
		found := false
		for _, line := range textLines(text) {
			if found = pattern.MatchString(line); found {
				break
			}
		}
		if !found {
			return false
		}
	}
	for i := range g.All {
		if !g.All[i].holds(text, lower) {
			return false
		}
	}
	some := len(g.Any) == 0
	for i := range g.Any {
		if some = some || g.Any[i].holds(text, lower); some {
			break
		}
	}
	if !some {
		return false
	}
	for i := range g.Not {
		if g.Not[i].holds(text, lower) {
			return false
		}
	}
	return true
}

// Reading is what an agent's screen tells.
type Reading struct {
	State State
	// Skip says the screen tells nothing for now, as while the agent shows its
	// transcript over it: what was known before stands.
	Skip bool
	// Visible says the state is there to see, and not only assumed because
	// nothing else is.
	Visible bool
	// Reported says the agent told it itself, and no screen was read.
	Reported bool
	// Told says it is in the title or the progress, which the agent sets for
	// this, and not only in what the screen looks like.
	Told bool
	// Rule is the one that decided, "" for none.
	Rule string
}

// Shown is what an agent shows of itself: the title it sets, the progress it
// reports to the terminal, as in its OSC 9 ("4;3"), and its screen.
type Shown struct{ Title, Progress, Screen string }

// ReadScreen tells what an agent is doing from what it shows. One of herdr's agents is taken to be at its prompt when no rule says
// otherwise, and nothing is known of any other.
func ReadScreen(agent string, shown Shown) Reading {
	set := ruleSets()[agent]
	if set == nil || set.compile() != nil {
		if withoutRules[agent] {
			return Reading{State: Idle}
		}
		return Reading{}
	}
	var best *rule
	for i := range set.Rules {
		r := &set.Rules[i]
		if best != nil && best.Priority >= r.Priority {
			continue
		}
		text := region(r.Region, shown)
		if r.holds(text, strings.ToLower(text)) {
			best = r
		}
	}
	if best == nil {
		return Reading{State: Idle}
	}
	reading := Reading{Skip: best.Skip, Rule: best.ID, Told: strings.HasPrefix(best.Region, "osc_")}
	switch best.State {
	case "idle":
		reading.State, reading.Visible = Idle, best.VisibleIdle
	case "working":
		reading.State, reading.Visible = Working, best.VisibleWorking
	case "blocked":
		reading.State, reading.Visible = Waiting, best.VisibleBlocker
	}
	return reading
}

// withoutRules are agents of herdr's that it has no rules for.
var withoutRules = map[string]bool{"omp": true, "mastracode": true}

// region is the part of what an agent shows that a rule looks at.
func region(name string, shown Shown) string {
	screen := shown.Screen
	name = strings.TrimSpace(name)
	lines := textLines(screen)
	from := func(i int) string { return strings.Join(lines[min(max(i, 0), len(lines)):], "\n") }
	until := func(i int) string { return strings.Join(lines[:min(max(i, 0), len(lines))], "\n") }
	switch name {
	case "", "whole_recent":
		return screen
	case "osc_title":
		return shown.Title
	case "osc_progress":
		return shown.Progress
	case "after_last_prompt_marker":
		return from(lastLine(lines, codexPrompt) + 1)
	case "before_current_prompt_marker":
		if at := currentPrompt(lines); at >= 0 {
			return until(at)
		}
		return screen
	case "whole_recent_without_current_prompt_marker":
		if currentPrompt(lines) >= 0 {
			return ""
		}
		return screen
	case "prompt_box_body":
		top := promptBox(lines)
		if top < 0 {
			return ""
		}
		end := top + 1
		for end < len(lines) && !horizontalRule(lines[end]) {
			end++
		}
		return strings.Join(lines[top+1:end], "\n")
	case "above_prompt_box", "last_non_empty_above_prompt_box":
		above := screen
		if top := promptBox(lines); top >= 0 {
			above = until(top)
		}
		if name == "above_prompt_box" {
			return above
		}
		all := textLines(above)
		if at := lastLine(all, notEmpty); at >= 0 {
			return all[at]
		}
		return ""
	case "after_last_horizontal_rule":
		return from(lastLine(lines, horizontalRule) + 1)
	}
	kind, count, ok := strings.Cut(strings.TrimSuffix(name, ")"), "(")
	n, err := strconv.Atoi(count)
	if !ok || err != nil {
		return ""
	}
	switch kind {
	case "bottom_lines":
		return from(len(lines) - n)
	case "bottom_non_empty_lines":
		start := len(lines)
		for i := len(lines) - 1; i >= 0 && n > 0; i-- {
			if notEmpty(lines[i]) {
				start, n = i, n-1
			}
		}
		return from(start)
	case "top_non_empty_lines":
		end := 0
		for i := 0; i < len(lines) && n > 0; i++ {
			if notEmpty(lines[i]) {
				end, n = i+1, n-1
			}
		}
		return until(end)
	}
	return ""
}

// lastLine is the last line that is so, -1 for none.
func lastLine(lines []string, is func(string) bool) int {
	for i := len(lines) - 1; i >= 0; i-- {
		if is(lines[i]) {
			return i
		}
	}
	return -1
}

func notEmpty(line string) bool { return strings.TrimSpace(line) != "" }

func codexPrompt(line string) bool { return line == "›" || strings.HasPrefix(line, "› ") }

// codexBlock starts something Codex says.
func codexBlock(line string) bool {
	for _, mark := range [...]string{"•", "■", "✗", "✓"} {
		if strings.HasPrefix(line, mark) {
			return true
		}
	}
	return false
}

// currentPrompt is the last prompt, unless Codex has said something below it.
func currentPrompt(lines []string) int {
	at := lastLine(lines, codexPrompt)
	if at >= 0 && lastLine(lines[at+1:], codexBlock) >= 0 {
		return -1
	}
	return at
}

// promptBox is the upper edge of the box that is typed in: the line before the
// last of those drawn across.
func promptBox(lines []string) int {
	last := lastLine(lines, horizontalRule)
	if last < 0 {
		return -1
	}
	return lastLine(lines[:last], horizontalRule)
}

// horizontalRule is a line drawn across, which may have a name at its end.
func horizontalRule(line string) bool {
	line = strings.TrimSpace(line)
	rest := strings.TrimLeft(line, "─")
	drawn := (len(line) - len(rest)) / len("─")
	return drawn >= 3 || drawn > 0 && strings.TrimSpace(rest) == ""
}
