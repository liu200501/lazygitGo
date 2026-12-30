package repository

import (
	"regexp"
	"strings"
)

// OperationRefKind says what kind of name an operation moved.
type OperationRefKind int

const (
	OperationBookmark OperationRefKind = iota
	OperationTag
)

// OperationRef is a bookmark or a tag an operation made, moved or deleted.
type OperationRef struct {
	Kind OperationRefKind
	// Name is the name as jj writes it, without the remote.
	Name, Remote string
	// Before and After are what the name pointed at. A name that was not there
	// has none, and a conflicted one has several.
	Before, After []OperationTarget
	// Untracked says that a remote name is not tracked after the operation.
	Untracked bool
	// WasTracked says that it was tracked before.
	WasTracked bool
}

// OperationTarget is a commit a name pointed at.
type OperationTarget struct{ ChangeID, CommitID, Subject string }

var operationTargetLine = regexp.MustCompile(`^(\S+) ([0-9a-f]{8,}) ?(.*)$`)

// Refs reads the section as moved names. It is false for a section of another
// kind, or one with a line it does not know: that one is shown as jj wrote it.
func (section OperationSection) Refs() ([]OperationRef, bool) {
	var kind OperationRefKind
	remote := false
	switch section.Title {
	case "Changed local bookmarks":
	case "Changed remote bookmarks":
		remote = true
	case "Changed local tags":
		kind = OperationTag
	case "Changed remote tags":
		kind, remote = OperationTag, true
	default:
		return nil, false
	}
	var refs []OperationRef
	for _, line := range section.Lines {
		after := strings.HasPrefix(line, "+ ")
		if !after && !strings.HasPrefix(line, "- ") {
			name, ok := strings.CutSuffix(line, ":")
			if !ok || name == "" {
				return nil, false
			}
			ref := OperationRef{Kind: kind, Name: name}
			if at := strings.LastIndexByte(name, '@'); remote && at > 0 {
				ref.Name, ref.Remote = name[:at], name[at+1:]
			}
			refs = append(refs, ref)
			continue
		}
		if len(refs) == 0 {
			return nil, false
		}
		ref := &refs[len(refs)-1]
		text := line[2:]
		if rest, ok := strings.CutPrefix(text, "untracked "); ok && remote {
			text = rest
			ref.Untracked = ref.Untracked || after
		} else if rest, ok := strings.CutPrefix(text, "tracked "); ok && remote {
			text = rest
			ref.WasTracked = ref.WasTracked || !after
		}
		if text == "(absent)" {
			continue
		}
		// A conflicted name lists the targets that were added and removed. Only
		// the added ones are where it points.
		if strings.HasPrefix(text, "(removed) ") {
			continue
		}
		text = strings.TrimPrefix(text, "(added) ")
		match := operationTargetLine.FindStringSubmatch(text)
		if match == nil {
			return nil, false
		}
		subject := match[3]
		if _, text, ok := strings.Cut(subject, "\t"); ok {
			subject = text
		}
		target := OperationTarget{ChangeID: match[1], CommitID: match[2], Subject: subject}
		if after {
			ref.After = append(ref.After, target)
		} else {
			ref.Before = append(ref.Before, target)
		}
	}
	return refs, true
}
