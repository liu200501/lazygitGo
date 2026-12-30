package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"maps"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/FleetingEcho/lazygitGo/internal/forge"
	"github.com/egoist/mygo/ui"
)

// Where a repository's issues are. That need not be the server its code is on:
// a company may keep its code on GitLab and its issues in Jira or a tracker of
// its own. Trackers are saved once, by name, and every repository says for
// itself which it uses, by default its Git host's own issues.

// issueTracker is a place for issues other than a Git host's own.
type issueTracker struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Link is an issue's address, with {id} where its number or key goes.
	Link string `json:"link,omitempty"`
	// ListURL is the page of all issues, which the toolbar opens.
	ListURL string `json:"listURL,omitempty"`
	// Keys are the project keys of a tracker whose issues read ABC-123. With
	// none its issues read #123.
	Keys []string `json:"keys,omitempty"`
}

// issueHostSource stands for the Git host's own issues among the sources.
const issueHostSource = "host"

// issueChoice is where one repository's issues are.
type issueChoice struct {
	// Sources are tracker ids and issueHostSource. A number belongs to the
	// first of them that takes its form.
	Sources []string `json:"sources,omitempty"`
	// Off says the repository has no issues to link to.
	Off bool `json:"off,omitempty"`
	// Group is the server and group the repository is in, to suggest the same
	// tracker for its neighbours.
	Group string `json:"group,omitempty"`
}

func (c issueChoice) usesHost() bool { return !c.Off && slices.Contains(c.Sources, issueHostSource) }

func issueTrackerIndex(trackers []issueTracker, id string) int {
	return slices.IndexFunc(trackers, func(t issueTracker) bool { return t.ID == id })
}

// --- settings ---

func normalizeIssueKeys(keys []string) []string {
	var result []string
	for _, key := range keys {
		key = strings.ToUpper(strings.Trim(strings.TrimSpace(key), "-"))
		if issueKeyName.MatchString(key) && !slices.Contains(result, key) {
			result = append(result, key)
		}
	}
	return result
}

var issueKeyName = regexp.MustCompile(`^[A-Z][A-Z0-9_]+$`)

// normalizeIssueLink makes a template of an address: one that does not say
// where the number goes has it at its end.
func normalizeIssueLink(link string) string {
	link = strings.TrimSpace(link)
	if link != "" && !strings.Contains(link, "{id}") {
		link += "{id}"
	}
	return link
}

func uniqueIssueTrackerName(trackers []issueTracker, name, except string) string {
	name = strings.Join(strings.Fields(name), " ")
	taken := func(name string) bool {
		return slices.ContainsFunc(trackers, func(t issueTracker) bool { return t.ID != except && strings.EqualFold(t.Name, name) })
	}
	result := name
	for n := 2; taken(result); n++ {
		result = name + " (" + strconv.Itoa(n) + ")"
	}
	return result
}

func normalizeIssueTrackers(trackers []issueTracker) []issueTracker {
	var result []issueTracker
	for _, t := range trackers {
		t.ID, t.Link, t.ListURL, t.Keys = strings.TrimSpace(t.ID), normalizeIssueLink(t.Link), strings.TrimSpace(t.ListURL), normalizeIssueKeys(t.Keys)
		if !validHostingProfileID(t.ID) || t.ID == issueHostSource || t.Link == "" && t.ListURL == "" || issueTrackerIndex(result, t.ID) >= 0 {
			continue
		}
		if strings.TrimSpace(t.Name) == "" {
			t.Name = issueTrackerDefaultName(t)
		}
		t.Name = uniqueIssueTrackerName(result, t.Name, "")
		result = append(result, t)
	}
	return result
}

func normalizeIssueChoice(choice issueChoice, trackers []issueTracker) (issueChoice, bool) {
	if choice.Off {
		return issueChoice{Off: true, Group: choice.Group}, true
	}
	var sources []string
	for _, id := range choice.Sources {
		if (id == issueHostSource || issueTrackerIndex(trackers, id) >= 0) && !slices.Contains(sources, id) {
			sources = append(sources, id)
		}
	}
	choice.Sources = sources
	return choice, len(sources) > 0
}

func normalizeIssueChoices(choices map[string]issueChoice, trackers []issueTracker) map[string]issueChoice {
	result := map[string]issueChoice{}
	for path, choice := range choices {
		if choice, ok := normalizeIssueChoice(choice, trackers); ok && strings.TrimSpace(path) != "" {
			result[cleanRecentPath(path)] = choice
		}
	}
	if len(result) == 0 {
		return nil
	}
	return result
}

func issueTrackerDefaultName(t issueTracker) string {
	for _, address := range []string{t.Link, t.ListURL} {
		if host := hostingHostname(address); host != "" {
			return host
		}
	}
	return "Issues"
}

// adoptIssueTracker finds the saved tracker with the same addresses, or saves
// this one, and returns its id. The id comes from the addresses, so that
// settings read twice before they are saved agree.
func adoptIssueTracker(trackers *[]issueTracker, t issueTracker) string {
	t.Link, t.Keys = normalizeIssueLink(t.Link), normalizeIssueKeys(t.Keys)
	for _, saved := range *trackers {
		if saved.Link == t.Link && saved.ListURL == t.ListURL && slices.Equal(saved.Keys, t.Keys) {
			return saved.ID
		}
	}
	sum := sha256.Sum256([]byte(t.Link + "\x00" + t.ListURL + "\x00" + strings.Join(t.Keys, ",")))
	t.ID = "tracker-" + hex.EncodeToString(sum[:8])
	for n := 2; issueTrackerIndex(*trackers, t.ID) >= 0; n++ {
		t.ID = "tracker-" + hex.EncodeToString(sum[:8]) + "-" + strconv.Itoa(n)
	}
	if strings.TrimSpace(t.Name) == "" {
		t.Name = issueTrackerDefaultName(t)
	}
	t.Name = uniqueIssueTrackerName(*trackers, t.Name, "")
	*trackers = append(slices.Clone(*trackers), t)
	return t.ID
}

// issueGroupOf is the server and group of a project's address.
func issueGroupOf(projectURL string) string {
	parsed, err := url.Parse(projectURL)
	if err != nil || parsed.Host == "" {
		return ""
	}
	group := path.Dir(strings.Trim(parsed.Path, "/"))
	if group == "." || group == "/" || group == "" {
		return ""
	}
	return strings.ToLower(parsed.Host + "/" + group)
}

// issueChoiceForAddresses is the choice that two addresses, as a configuration
// once held them, amount to; false for those of the host's own issues.
func issueChoiceForAddresses(trackers *[]issueTracker, account hostingAccount, project string, t issueTracker) (issueChoice, bool) {
	var choice issueChoice
	t.Link, t.ListURL = strings.TrimSpace(t.Link), strings.TrimSpace(t.ListURL)
	if project != "" {
		projectURL := account.URL + "/" + project
		choice.Group = issueGroupOf(projectURL)
		if normalizeIssueLink(t.Link) == defaultHostingIssueLink(account.Provider, projectURL) {
			t.Link = ""
		}
		if strings.TrimRight(t.ListURL, "/") == defaultHostingIssuesURL(account.Provider, projectURL) {
			t.ListURL = ""
		}
	}
	if t.Link == "" && t.ListURL == "" {
		return choice, false
	}
	choice.Sources = []string{adoptIssueTracker(trackers, t)}
	// An address on the Git host itself is still about issues the app can read.
	if t.Link == "" || hostingHostname(t.Link) == hostingHostname(account.URL) {
		choice.Sources = append(choice.Sources, issueHostSource)
	}
	return choice, true
}

// migrateIssueAddresses turns the issue addresses each hosting configuration
// and each repository once held into trackers and choices. Numbers lead where
// they did; one address shared by several repositories becomes one tracker.
func migrateIssueAddresses(s *appSettings) {
	hadDefault := map[string]bool{}
	accounts := slices.Clone(s.HostingAccounts)
	for i := range accounts {
		account := &accounts[i]
		if account.IssueLink == "" && account.IssuesURL == "" {
			continue
		}
		hadDefault[account.ID] = true
		if choice, ok := issueChoiceForAddresses(&s.IssueTrackers, *account, account.Project,
			issueTracker{Link: account.IssueLink, ListURL: account.IssuesURL}); ok && account.Issues == nil {
			account.Issues = &choice
		}
		account.IssueLink, account.IssuesURL = "", ""
	}
	s.HostingAccounts = accounts
	bindings := maps.Clone(s.HostingBindings)
	for _, key := range slices.Sorted(maps.Keys(bindings)) {
		binding := bindings[key]
		link, list := binding.IssueLink, binding.IssuesURL
		binding.IssueLink, binding.IssuesURL = "", ""
		bindings[key] = binding
		at := slices.IndexFunc(accounts, func(account hostingAccount) bool { return account.ID == binding.ProfileID })
		if _, chosen := s.IssueChoices[key]; chosen || at < 0 || link == "" && list == "" && !hadDefault[binding.ProfileID] {
			continue
		}
		choice, ok := issueChoiceForAddresses(&s.IssueTrackers, accounts[at], binding.Project, issueTracker{Link: link, ListURL: list})
		if !ok {
			if !hadDefault[binding.ProfileID] {
				continue
			}
			// The repository's own addresses came before the configuration's.
			choice.Sources = []string{issueHostSource}
		}
		s.setIssueChoice(key, choice)
	}
	s.HostingBindings = bindings
}

// setIssueChoice replaces the map, which other windows may be reading.
func (s *appSettings) setIssueChoice(key string, choice issueChoice) {
	choices := maps.Clone(s.IssueChoices)
	if choices == nil {
		choices = map[string]issueChoice{}
	}
	choices[key] = choice
	s.IssueChoices = choices
}

// --- what a repository uses ---

// issueChoice is where the open repository's issues are, and whether it was
// said for this repository.
func (a *app) issueChoice() (choice issueChoice, chosen bool) {
	if a.session != nil {
		if choice, ok := a.settings.IssueChoices[hostingBindingKey(a.remoteWebRepositoryKey())]; ok {
			return choice, true
		}
		if account, ok := a.requestHostingAccount(); ok && account.Issues != nil {
			return *account.Issues, false
		}
	}
	return issueChoice{Sources: []string{issueHostSource}}, false
}

// hostIssuesURL is the Git host's own list of the repository's issues.
func (a *app) hostIssuesURL() string {
	if a.hostingNotApplied() {
		return ""
	}
	if a.changeRequests.issuesURL != "" {
		return a.changeRequests.issuesURL
	}
	if provider, project := a.changeRequestRemoteProject(); project != "" {
		return defaultHostingIssuesURL(provider, project)
	}
	return a.issuesWebURL()
}

// hostHasIssues says the app can read the Git host's issues. One it does not
// know yet is given the benefit of the doubt.
func (a *app) hostHasIssues() bool {
	provider := ""
	if account, bound := a.boundHostingAccount(); bound {
		provider = account.Provider
	} else {
		provider, _ = a.changeRequestRemoteProject()
	}
	return provider != hostingProviderGerrit && provider != hostingProviderBitbucket
}

// issuesPageFits says the Issues page has something to show here: a repository
// whose issues are elsewhere has none the app can read.
func (a *app) issuesPageFits() bool {
	choice, _ := a.issueChoice()
	return choice.usesHost() && a.hostHasIssues()
}

// issuesHiddenHere says the user hid the Issues page for this repository.
func (a *app) issuesHiddenHere() bool {
	return a.session != nil && len(a.settings.HiddenIssuePages) > 0 &&
		slices.Contains(a.settings.HiddenIssuePages, hostingBindingKey(a.remoteWebRepositoryKey()))
}

// hideIssuesOf leaves the Issues page out of a repository's sidebar, or puts
// it back. Links to its issues stay as they are.
func (a *app) hideIssuesOf(repoKey string, hide bool) {
	if repoKey == "" {
		return
	}
	hidden := slices.DeleteFunc(slices.Clone(a.settings.HiddenIssuePages), func(key string) bool { return key == repoKey })
	if hide {
		hidden = append(hidden, repoKey)
	}
	a.settings.HiddenIssuePages = hidden
	a.issueSettingsChanged()
}

// hideIssuesHere is the way out of an Issues page that has nothing to read.
func (a *app) hideIssuesHere() {
	key := hostingBindingKey(a.remoteWebRepositoryKey())
	if key == "" || len(a.visibleSections()) <= 1 {
		return
	}
	a.hideIssuesOf(key, true)
	a.notifyToast(appToast{
		id: "issues-hidden", kind: "success", title: "Issues is hidden for this repository",
		description: tr("Settings can show it again."),
		action:      "Undo",
		onAction:    func() { a.hideIssuesOf(key, false) },
		moreActions: []appToastAction{{label: "Hide in all repositories", onAction: func() {
			a.hideIssuesOf(key, false)
			a.setSectionVisible(sectionIssues, false)
			a.settingsChanged()
		}}},
		timeout: 10 * time.Second,
	})
}

// leaveHiddenIssues goes to Changes from an Issues page that is gone.
func (a *app) leaveHiddenIssues() {
	if a.workspaceTab != sectionIssues || a.sectionVisible(sectionIssues) {
		a.syncNavSelection()
		return
	}
	if a.sectionVisible(sectionChanges) {
		a.setWorkspaceTab(sectionChanges)
		return
	}
	a.ensureVisibleSection()
}

// requestIssuesURL is the page of issues the toolbar opens, "" for none.
func (a *app) requestIssuesURL() string {
	_, address := a.requestIssuesPage()
	return address
}

// requestIssuesPage is the page of the first of the repository's sources to
// have one, with the tracker's name, which is empty for the Git host.
func (a *app) requestIssuesPage() (tracker, address string) {
	choice, _ := a.issueChoice()
	for _, id := range choice.Sources {
		if id == issueHostSource {
			if address := a.hostIssuesURL(); address != "" {
				return "", address
			}
		} else if at := issueTrackerIndex(a.settings.IssueTrackers, id); at >= 0 {
			t := a.settings.IssueTrackers[at]
			if address := t.page(); address != "" {
				return t.Name, address
			}
		}
	}
	return "", ""
}

// page is the tracker's list of issues or, where none was given, the folder
// its issues are in: https://jira.example.com/ for .../browse/{id}, and
// https://example.com/bugs/ for .../bugs/view.php?id={id}.
func (t issueTracker) page() string {
	if t.ListURL != "" {
		return t.ListURL
	}
	parsed, err := url.Parse(t.Link)
	if err != nil || parsed.Host == "" || strings.Contains(parsed.Host, "{id}") {
		return ""
	}
	folder := parsed.Path
	if before, _, inPath := strings.Cut(folder, "{id}"); inPath {
		// The part before the number names what it is, as browse or issue.
		folder = strings.TrimRight(before[:strings.LastIndexByte(before, '/')+1], "/")
	}
	home := url.URL{Scheme: parsed.Scheme, Host: parsed.Host, Path: folder[:strings.LastIndexByte(folder, '/')+1]}
	if home.Path == "" {
		home.Path = "/"
	}
	if address := home.String(); ui.SafeToOpen(address) {
		return address
	}
	return ""
}

// issueRules say where the issues named in a text are. They compare, so that a
// page can be built again when they change.
type issueRules struct {
	number string // the address of #123
	keyed  string // a line for each project key: the key, a tab, the address
}

func (r issueRules) none() bool { return r.number == "" && r.keyed == "" }

func (a *app) issueRules() issueRules {
	var rules issueRules
	var keyed strings.Builder
	seen := map[string]bool{}
	choice, _ := a.issueChoice()
	for _, id := range choice.Sources {
		var t issueTracker
		if id == issueHostSource {
			if address := a.hostIssuesURL(); address != "" {
				t.Link = strings.TrimRight(address, "/") + "/{id}"
			}
		} else if at := issueTrackerIndex(a.settings.IssueTrackers, id); at >= 0 {
			t = a.settings.IssueTrackers[at]
		}
		switch {
		case t.Link == "":
		case len(t.Keys) == 0:
			if rules.number == "" {
				rules.number = t.Link
			}
		default:
			for _, key := range t.Keys {
				if !seen[key] {
					seen[key] = true
					keyed.WriteString(key + "\t" + t.Link + "\n")
				}
			}
		}
	}
	rules.keyed = keyed.String()
	return rules
}

// issueReference is an issue named in a text: #1234, or ABC-123. A single
// digit is a step or a rank, not an issue.
var issueReference = regexp.MustCompile(`(^|[^\w&/#-])(#(\d{2,12})|([A-Z][A-Z0-9_]+)-\d{1,12})\b`)

type foundIssue struct {
	from, to int
	address  string
}

func (r issueRules) find(text string) []foundIssue {
	if r.none() {
		return nil
	}
	var found []foundIssue
	for _, m := range issueReference.FindAllStringSubmatchIndex(text, -1) {
		template, id := r.number, ""
		if m[6] >= 0 {
			id = text[m[6]:m[7]]
		} else {
			id = text[m[4]:m[5]]
			_, after, ok := strings.Cut("\n"+r.keyed, "\n"+text[m[8]:m[9]]+"\t")
			if !ok {
				continue
			}
			template, _, _ = strings.Cut(after, "\n")
		}
		if template == "" {
			continue
		}
		if address, ok := issueAddress(template, id); ok {
			found = append(found, foundIssue{m[4], m[5], address})
		}
	}
	return found
}

// issueAddress is the address of issue id under template, and whether it is one
// to open.
func issueAddress(template, id string) (string, bool) {
	address := strings.ReplaceAll(normalizeIssueLink(template), "{id}", id)
	address = strings.NewReplacer("(", "%28", ")", "%29", " ", "%20").Replace(address)
	return address, ui.SafeToOpen(address)
}

// alreadyLinked are the parts of a line of Markdown that lead somewhere, or
// are not text at all.
var alreadyLinked = regexp.MustCompile(`!?\[[^\]\n]*\](?:\([^)\n]*\)|\[[^\]\n]*\])|<[^>\n]+>|https?://\S+`)

// linkIssueNumbers makes a Markdown link of each issue named outside code and
// outside the links that are there.
func linkIssueNumbers(text string, rules issueRules) string {
	if rules.none() {
		return text
	}
	linked := func(text string) string {
		var out strings.Builder
		done := 0
		for _, issue := range rules.find(text) {
			out.WriteString(text[done:issue.from] + "[" + text[issue.from:issue.to] + "](" + issue.address + ")")
			done = issue.to
		}
		return out.String() + text[done:]
	}
	lines := strings.Split(text, "\n")
	fenced := false
	for i, line := range lines {
		if start := strings.TrimSpace(line); strings.HasPrefix(start, "```") || strings.HasPrefix(start, "~~~") {
			fenced = !fenced
			continue
		}
		if fenced {
			continue
		}
		parts := strings.Split(line, "`")
		for j := 0; j < len(parts); j += 2 { // odd parts are inline code
			var out strings.Builder
			done := 0
			for _, kept := range alreadyLinked.FindAllStringIndex(parts[j], -1) {
				out.WriteString(linked(parts[j][done:kept[0]]) + parts[j][kept[0]:kept[1]])
				done = kept[1]
			}
			parts[j] = out.String() + linked(parts[j][done:])
		}
		lines[i] = strings.Join(parts, "`")
	}
	return strings.Join(lines, "\n")
}

// --- opening an issue in the app ---

// hostIssueNumber is the number of the Git host's own issue at address.
func (a *app) hostIssueNumber(address string) (int, bool) {
	list := strings.TrimRight(a.hostIssuesURL(), "/")
	if list == "" {
		return 0, false
	}
	rest, ok := strings.CutPrefix(address, list+"/")
	if !ok {
		// GitLab writes both for the same issue.
		if project, isGitLab := strings.CutSuffix(list, "/-/issues"); isGitLab {
			rest, ok = strings.CutPrefix(address, project+"/-/work_items/")
		}
	}
	if !ok {
		return 0, false
	}
	number, err := strconv.Atoi(rest)
	return number, err == nil && number > 0
}

// openIssueHere shows an issue of the Git host on the Issues page. GitHub and
// Gitea number their pull requests along with the issues; one of those, or an
// issue that cannot be read, opens in the browser instead.
func (a *app) openIssueHere(number int, address string) {
	st := &a.issues
	if at := slices.IndexFunc(st.items, func(i forge.Issue) bool { return i.Number == number }); at >= 0 {
		a.setWorkspaceTab(sectionIssues)
		a.chooseIssueRow(at)
		st.list.Choose(at)
		return
	}
	client := a.issueClient()
	if client == nil {
		a.openExternalURL(address)
		return
	}
	if st.opening == number {
		return
	}
	st.opening = number
	from, generation := a.workspaceTab, a.generation
	ctx := a.issueWorkContext()
	go func() {
		defer a.recoverBackground()
		detail, err := client.GetIssue(ctx, forge.Issue{Number: number})
		a.updateChanged(func() bool {
			st := &a.issues
			if generation != a.generation || st.opening != number {
				return false
			}
			st.opening = 0
			if ctx.Err() == context.Canceled || a.workspaceTab != from {
				return false
			}
			issue := detail.Issue
			if err != nil || issue.Number != number || strings.Contains(issue.URL, "/pull/") || strings.Contains(issue.URL, "/pulls/") {
				a.openExternalURL(address)
				return true
			}
			if !st.loaded {
				st.created = &issue
				a.setWorkspaceTab(sectionIssues)
				return true
			}
			if !slices.ContainsFunc(st.items, func(i forge.Issue) bool { return i.Number == number }) {
				st.items = append([]forge.Issue{issue}, st.items...)
			}
			a.setWorkspaceTab(sectionIssues)
			at := slices.IndexFunc(st.items, func(i forge.Issue) bool { return i.Number == number })
			st.list.Choose(at)
			a.chooseIssueRow(at)
			return true
		})
	}()
}

// --- learning a tracker from an address ---

var (
	issueKeyInAddress = regexp.MustCompile(`([A-Z][A-Z0-9_]+)-\d+`)
	issueDigits       = regexp.MustCompile(`\d+`)
	issueQueryName    = regexp.MustCompile(`(?i)(^|[^a-z])(id|issue|ticket|bug|no|num|number|key)[a-z]*$|id$`)
	issueListWord     = regexp.MustCompile(`(?i)^(issues?|work_items|tickets?|bugs?|tasks?|stories)$`)
)

// trackerFromAddress works out a tracker from the address of one of its
// issues: https://jira.example.com/browse/ABC-123 or
// https://tracker.example.com/view?id=1234.
func trackerFromAddress(address string) (issueTracker, bool) {
	address = strings.TrimSpace(address)
	parsed, err := url.Parse(address)
	if err != nil || parsed.Hostname() == "" || parsed.User != nil || !ui.SafeToOpen(address) {
		return issueTracker{}, false
	}
	origin := strings.Index(address, "://") + len("://") + len(parsed.Host)
	rest := address[origin:]
	made := func(from int) string { return address[:origin] + rest[:from] + "{id}" }
	query := strings.IndexAny(rest, "?#")
	if query < 0 {
		query = len(rest)
	}
	// A key anywhere is an issue's; the last one, as a board may be named first.
	if found := issueKeyInAddress.FindAllStringSubmatchIndex(rest, -1); len(found) > 0 {
		m := found[len(found)-1]
		t := issueTracker{Link: made(m[0]) + tailOfAddress(rest, m[1], query), Keys: []string{rest[m[2]:m[3]]}}
		if strings.HasSuffix(rest[:m[0]], "/browse/") {
			t.ListURL = address[:origin] + rest[:m[3]]
		}
		t.Name = issueTrackerDefaultName(t)
		return t, true
	}
	best := []int(nil)
	// A number that is the whole of a query's value, by a telling name first.
	for from := query; from < len(rest); {
		from++
		to := len(rest)
		if at := strings.IndexAny(rest[from:], "&#?"); at >= 0 {
			to = from + at
		}
		name, value, ok := strings.Cut(rest[from:to], "=")
		if _, err := strconv.ParseUint(value, 10, 64); ok && err == nil && issueQueryName.MatchString(name) {
			best = []int{from + len(name) + 1, to}
			break
		}
		from = to
	}
	if best == nil {
		// Else the last part of the path that is a number, else the last number.
		for _, m := range issueDigits.FindAllStringIndex(rest, -1) {
			whole := rest[m[0]-1] == '/' && (m[1] == len(rest) || strings.ContainsRune("/?#-", rune(rest[m[1]])))
			if whole && m[1] <= query {
				best = m
			}
		}
	}
	if best == nil {
		if all := issueDigits.FindAllStringIndex(rest, -1); len(all) > 0 {
			best = all[len(all)-1]
		}
	}
	if best == nil {
		return issueTracker{}, false
	}
	t := issueTracker{Link: made(best[0]) + tailOfAddress(rest, best[1], query)}
	if best[1] <= query && rest[best[0]-1] == '/' {
		if parent := strings.TrimRight(rest[:best[0]], "/"); issueListWord.MatchString(path.Base(parent)) {
			t.ListURL = address[:origin] + parent
		}
	}
	t.Name = issueTrackerDefaultName(t)
	return t, true
}

// tailOfAddress is what follows the number: the rest of its own path or query
// belongs to the address, a place on the page does not. What comes after a
// number in the path is about that one issue, as its title, and is left out.
func tailOfAddress(rest string, to, query int) string {
	if to <= query {
		if strings.HasPrefix(rest[to:], ".") {
			return rest[to:query] // as in issue-12.html
		}
		return ""
	}
	tail, _, _ := strings.Cut(rest[to:], "#")
	return tail
}

// --- suggesting ---

func (a *app) issueGroup() string {
	if _, project := a.changeRequestRemoteProject(); project != "" {
		return issueGroupOf(project)
	}
	for _, remote := range a.snapshot.Remotes {
		if group := issueGroupOf(a.remoteWebAddress(remote)); group != "" {
			return group
		}
	}
	return ""
}

// suggestedIssues is what the other repositories of this one's group use, for
// a repository that has not said where its issues are.
func (a *app) suggestedIssues() (choice issueChoice, name string, ok bool) {
	if a.session == nil || len(a.settings.IssueTrackers) == 0 || len(a.settings.IssueChoices) == 0 {
		return choice, "", false
	}
	if current, chosen := a.issueChoice(); chosen || !slices.Equal(current.Sources, []string{issueHostSource}) {
		return choice, "", false
	}
	group := a.issueGroup()
	if group == "" {
		return choice, "", false
	}
	for _, key := range slices.Sorted(maps.Keys(a.settings.IssueChoices)) {
		other := a.settings.IssueChoices[key]
		if other.Off || other.Group != group {
			continue
		}
		for _, id := range other.Sources {
			if at := issueTrackerIndex(a.settings.IssueTrackers, id); at >= 0 {
				return other, a.settings.IssueTrackers[at].Name, true
			}
		}
	}
	return choice, "", false
}

// --- changing ---

// chooseIssues saves where a repository's issues are. No source is none at all.
func (a *app) chooseIssues(repoKey string, sources []string) {
	if repoKey == "" {
		return
	}
	choice := issueChoice{Sources: sources, Off: len(sources) == 0, Group: a.settings.IssueChoices[repoKey].Group}
	if a.session != nil && repoKey == hostingBindingKey(a.remoteWebRepositoryKey()) {
		choice.Group = a.issueGroup()
	}
	a.settings.setIssueChoice(repoKey, choice)
	a.issueSettingsChanged()
}

func (a *app) issueSettingsChanged() {
	a.saveSettings()
	a.leaveHiddenIssues()
	if a.onIssueTrackersChanged != nil {
		a.onIssueTrackersChanged()
	}
}

// issueSourcesOf is what the repository of the settings dialog uses.
func (a *app) issueSourcesOf(repoKey string) []string {
	if a.session != nil && repoKey == hostingBindingKey(a.remoteWebRepositoryKey()) {
		choice, _ := a.issueChoice()
		return choice.Sources
	}
	if choice, ok := a.settings.IssueChoices[repoKey]; ok {
		return choice.Sources
	}
	if binding, ok := a.hostingBindingForRepository(repoKey); ok {
		if at := a.hostingAccountIndexByID(binding.ProfileID); at >= 0 && a.settings.HostingAccounts[at].Issues != nil {
			return a.settings.HostingAccounts[at].Issues.Sources
		}
	}
	return []string{issueHostSource}
}

// withIssueSource adds a source. A tracker comes first, and where its issues
// read #123 it takes the place of the host's, which read the same; the host
// can be added again behind it.
func withIssueSource(sources []string, id string, trackers []issueTracker) []string {
	sources = slices.DeleteFunc(slices.Clone(sources), func(s string) bool { return s == id })
	at := issueTrackerIndex(trackers, id)
	if at < 0 {
		return append(sources, id)
	}
	if len(trackers[at].Keys) == 0 {
		sources = slices.DeleteFunc(sources, func(s string) bool { return s == issueHostSource })
	}
	return append([]string{id}, sources...)
}

func (a *app) toggleIssueSource(repoKey, id string) {
	sources := a.issueSourcesOf(repoKey)
	if slices.Contains(sources, id) {
		sources = slices.DeleteFunc(slices.Clone(sources), func(s string) bool { return s == id })
	} else {
		sources = withIssueSource(sources, id, a.settings.IssueTrackers)
	}
	a.chooseIssues(repoKey, sources)
}

func (a *app) issueTrackerUses(id string) int {
	count := 0
	for _, choice := range a.settings.IssueChoices {
		if slices.Contains(choice.Sources, id) {
			count++
		}
	}
	return count
}

func (a *app) deleteIssueTracker(id string) {
	a.settings.IssueTrackers = slices.DeleteFunc(slices.Clone(a.settings.IssueTrackers), func(t issueTracker) bool { return t.ID == id })
	// A repository left without a source goes back to its host's issues.
	a.settings.IssueChoices = normalizeIssueChoices(a.settings.IssueChoices, a.settings.IssueTrackers)
	a.settings.HostingAccounts = slices.Clone(a.settings.HostingAccounts)
	for i := range a.settings.HostingAccounts {
		if saved := a.settings.HostingAccounts[i].Issues; saved != nil {
			a.settings.HostingAccounts[i].Issues = nil
			if choice, ok := normalizeIssueChoice(*saved, a.settings.IssueTrackers); ok {
				a.settings.HostingAccounts[i].Issues = &choice
			}
		}
	}
	a.issueSettingsChanged()
}

func (a *app) confirmDeleteIssueTracker(t issueTracker) {
	detail := ""
	if count := a.issueTrackerUses(t.ID); count > 0 {
		detail = trf("Used by %d repositories; those with no other tracker go back to their Git host's issues.", count)
	}
	a.askConfirm(confirmRequest{
		title: "Delete issue tracker", message: trf("Delete the issue tracker “%s”?", t.Name), detail: detail,
		confirmLabel: "Delete", destructive: true, run: func() { a.deleteIssueTracker(t.ID) },
	})
}
