package hooks

import "slices"

// oldSecretRules are the rules the secrets preset stood for until it read every
// commit. A list kept from then holds them written out.
var oldSecretRules = []Rule{
	{Name: "AWS access key", Regex: `\b(AKIA|ASIA)[0-9A-Z]{16}\b`, Hint: []string{"AKIA", "ASIA"}},
	{Name: "Private key", Regex: `-----BEGIN (RSA |EC |DSA |OPENSSH |PGP |ENCRYPTED )?PRIVATE KEY`, Hint: []string{"PRIVATE KEY"}},
	{Name: "GitHub token", Regex: `\bgh[pousr]_[A-Za-z0-9]{36,}\b`, Hint: []string{"ghp_", "gho_", "ghu_", "ghs_", "ghr_"}},
	{Name: "Slack token", Regex: `\bxox[abprs]-[A-Za-z0-9-]{10,}`, Hint: []string{"xox"}},
	{Name: "Stripe live key", Regex: `\b[sr]k_live_[0-9a-zA-Z]{20,}`, Hint: []string{"_live_"}},
	{Name: "Google API key", Regex: `\bAIza[0-9A-Za-z_-]{35}\b`, Hint: []string{"AIza"}},
	{Name: "Hard-coded secret", Regex: `(?i)\b(api[_-]?key|secret|passwd|password|token)\b["']?\s*[:=]\s*["'][^"'\s]{16,}["']`, Hint: []string{"=", ":"}},
}

// oldTerms are the debug terms of before: fmt.Println is how a Go program
// prints, not a leftover.
const oldTerms = DefaultTerms + ", fmt.Println("

const oldConflictRegex = `^(<{7} |>{7} |={7}$)`

// UpgradePresets brings the rules a kept list got from the built-in checks up to
// what those checks are now. A rule the user changed is the user's and stays.
func UpgradePresets(list []Hook) []Hook {
	list = slices.Clone(list)
	fresh := rulesFor(KindSecrets, nil, "", 0)
	for i := range list {
		rules := slices.Clone(list[i].Rules)
		upgraded := 0
		for j, r := range rules {
			switch {
			case isOldSecretRule(r):
				at := slices.IndexFunc(fresh, func(f Rule) bool { return f.Name == r.Name })
				rules[j] = fresh[at]
				rules[j].Message, rules[j].Severity, rules[j].If = r.Message, r.Severity, r.If
				upgraded++
			case r.Regex == oldConflictRegex && !r.Not:
				rules[j].Regex, rules[j].Hint = conflictRegex, slices.Clone(conflictHints)
			case r.Name == "Debug leftovers" && slices.Equal(r.Words, List(oldTerms)):
				rules[j].Words = List(DefaultTerms)
			case r.Name == "Files not allowed" && !r.Not && len(r.Glob) > 0 && slices.Equal(r.Targets, []string{TargetPaths}):
				rules[j].Targets = []string{TargetHistoryPaths}
			}
		}
		// The whole preset gets the shapes it has gained; a part of it was
		// picked on purpose.
		if upgraded == len(oldSecretRules) {
			for _, f := range fresh {
				if !slices.ContainsFunc(rules, func(r Rule) bool { return r.Name == f.Name }) {
					rules = append(rules, f)
				}
			}
		}
		list[i].Rules = rules
	}
	return list
}

func isOldSecretRule(r Rule) bool {
	return !r.Not && slices.Equal(r.Targets, []string{TargetAddedLines}) && slices.ContainsFunc(oldSecretRules, func(old Rule) bool {
		return r.Name == old.Name && r.Regex == old.Regex && slices.Equal(r.Hint, old.Hint)
	})
}
