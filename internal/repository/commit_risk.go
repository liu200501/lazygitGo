package repository

import (
	"context"
	"fmt"
	"path"
	"regexp"
	"strconv"
	"strings"
)

// CommitRiskKind is why a staged change deserves a second look.
type CommitRiskKind uint8

const (
	// RiskSecretContent is an added line that holds a key or token.
	RiskSecretContent CommitRiskKind = iota
	// RiskSecretFile is a new file of a kind that usually holds secrets.
	RiskSecretFile
	// RiskLargeFile is a file too big to remove from history cheaply.
	RiskLargeFile
)

// CommitRisk is one finding about the staged changes. It never carries the
// secret itself.
type CommitRisk struct {
	Kind CommitRiskKind
	Path string
	// Line is where RiskSecretContent was found.
	Line int
	// What names the kind of secret, such as "AWS access key".
	What string
	// Bytes is the size of a RiskLargeFile.
	Bytes int64
}

// CommitRiskSession looks over the staged changes before they are committed.
type CommitRiskSession interface {
	StagedRisks(context.Context) ([]CommitRisk, error)
}

const (
	commitRiskLargeBytes = 10 << 20
	// Files above this are not read for secrets: they are data, not source.
	commitRiskScanBytes = 1 << 20
	commitRiskScanFiles = 500
	commitRiskLimit     = 50
)

// secretPatterns match credentials with a recognisable shape. Guessing at
// "password = …" would warn so often that the warning would be ignored.
var secretPatterns = []struct {
	what    string
	pattern *regexp.Regexp
}{
	{"private key", regexp.MustCompile(`-----BEGIN (?:[A-Z]+ )*PRIVATE KEY(?: BLOCK)?-----`)},
	{"AWS access key", regexp.MustCompile(`\b(?:AKIA|ASIA)[0-9A-Z]{16}\b`)},
	{"GitHub token", regexp.MustCompile(`\b(?:gh[pousr]_[A-Za-z0-9]{36}|github_pat_[A-Za-z0-9_]{60,})`)},
	{"GitLab token", regexp.MustCompile(`\bglpat-[A-Za-z0-9_-]{20,}`)},
	{"Slack token", regexp.MustCompile(`\bxox[abprs]-[0-9]{8,}-[A-Za-z0-9-]{10,}`)},
	{"Google API key", regexp.MustCompile(`\bAIza[0-9A-Za-z_-]{35}`)},
	{"Stripe secret key", regexp.MustCompile(`\b[rs]k_live_[0-9A-Za-z]{24,}`)},
	{"AI service API key", regexp.MustCompile(`\bsk-(?:ant-|proj-)[A-Za-z0-9_-]{32,}`)},
}

// secretFileName reports whether a file of this name usually holds secrets.
func secretFileName(file string) bool {
	name := strings.ToLower(path.Base(file))
	switch name {
	case ".env", "id_rsa", "id_dsa", "id_ecdsa", "id_ed25519", "credentials.json", ".netrc":
		return true
	}
	if rest, ok := strings.CutPrefix(name, ".env."); ok {
		// Templates are meant to be committed.
		switch rest {
		case "example", "sample", "template", "dist", "defaults":
			return false
		}
		return true
	}
	return strings.HasSuffix(name, ".p12") || strings.HasSuffix(name, ".pfx") || strings.HasSuffix(name, ".keystore")
}

// StagedRisks reads what is staged and reports likely secrets and very large
// files. It changes nothing.
func (s *gitSession) StagedRisks(ctx context.Context) ([]CommitRisk, error) {
	raw, err := s.historyChangeGit(ctx, "", "diff", "--cached", "--raw", "-z", "--no-renames", "--no-abbrev", "--diff-filter=AMT")
	if err != nil {
		return nil, fmt.Errorf("check staged changes: %w", err)
	}
	type staged struct {
		path, object string
		added        bool
	}
	var files []staged
	fields := strings.Split(raw, "\x00")
	for i := 0; i+1 < len(fields); i += 2 {
		// ":<old mode> <new mode> <old object> <new object> <status>"
		meta := strings.Fields(fields[i])
		if len(meta) != 5 || meta[1] == "160000" {
			continue
		}
		files = append(files, staged{path: fields[i+1], object: meta[3], added: meta[4] == "A"})
	}
	if len(files) == 0 {
		return nil, nil
	}
	var objects strings.Builder
	for _, file := range files {
		objects.WriteString(file.object + "\n")
	}
	output, err := s.historyChangeGit(ctx, objects.String(), "cat-file", "--batch-check=%(objectsize)")
	if err != nil {
		return nil, fmt.Errorf("check staged changes: %w", err)
	}
	sizes := strings.Split(strings.TrimSpace(output), "\n")

	var risks []CommitRisk
	var scan []string
	for i, file := range files {
		var size int64
		if i < len(sizes) {
			size, _ = strconv.ParseInt(sizes[i], 10, 64)
		}
		if size >= commitRiskLargeBytes {
			risks = append(risks, CommitRisk{Kind: RiskLargeFile, Path: file.path, Bytes: size})
		}
		if file.added && secretFileName(file.path) {
			risks = append(risks, CommitRisk{Kind: RiskSecretFile, Path: file.path})
		}
		if size <= commitRiskScanBytes && len(scan) < commitRiskScanFiles {
			scan = append(scan, file.path)
		}
	}
	if len(scan) > 0 {
		args := []string{"--literal-pathspecs", "-c", "core.quotePath=false", "diff", "--cached", "-U0",
			"--no-color", "--no-ext-diff", "--no-textconv", "--no-renames", "--src-prefix=a/", "--dst-prefix=b/", "--"}
		patch, err := s.historyChangeGit(ctx, "", append(args, scan...)...)
		if err != nil {
			return nil, fmt.Errorf("check staged changes: %w", err)
		}
		risks = append(risks, secretLines(patch)...)
	}
	return risks[:min(len(risks), commitRiskLimit)], nil
}

// secretLines reports the added lines of a patch that hold a secret, at most
// one finding of a kind per file.
func secretLines(patch string) []CommitRisk {
	var risks []CommitRisk
	file, line, inHunk := "", 0, false
	seen := map[string]bool{}
	for text := range strings.SplitSeq(patch, "\n") {
		switch {
		case strings.HasPrefix(text, "diff --git "):
			inHunk = false
		case !inHunk && strings.HasPrefix(text, "+++ "):
			// Git ends a name that holds a space with a tab.
			file = strings.TrimPrefix(strings.TrimRight(strings.TrimPrefix(text, "+++ "), "\t"), "b/")
		case strings.HasPrefix(text, "@@ "):
			_, after, _ := strings.Cut(text, " +")
			start, _, _ := strings.Cut(after, " ")
			start, _, _ = strings.Cut(start, ",")
			line, _ = strconv.Atoi(start)
			inHunk = true
		case inHunk && strings.HasPrefix(text, "+"):
			for _, secret := range secretPatterns {
				key := file + "\x00" + secret.what
				if !seen[key] && secret.pattern.MatchString(text) {
					seen[key] = true
					risks = append(risks, CommitRisk{Kind: RiskSecretContent, Path: file, Line: line, What: secret.what})
				}
			}
			line++
		}
	}
	return risks
}
