package repository

import "encoding/json"

// CommitMarks are what points at a commit.
type CommitMarks struct {
	Tags []string
	// Refs are the branches, remote branches and HEAD that point at the commit,
	// where the log was read with full decorations (SearchCommits).
	Refs []CommitRef
}

// CommitJJ is what jj records of a commit beyond Git.
type CommitJJ struct {
	// ChangeID stays the same when jj rewrites the commit.
	ChangeID string
	// OperationID is set on jj operation log entries. Such a row has no Commit ID.
	OperationID   OperationID
	JJWorkspace   string
	JJDescription string
}

// commitMarks is nil where there is nothing to mark.
func commitMarks(tags []string, refs []CommitRef) *CommitMarks {
	if tags == nil && refs == nil {
		return nil
	}
	return &CommitMarks{Tags: tags, Refs: refs}
}

// Tags names the tags on the commit.
func (c Commit) Tags() []string {
	if c.Marks == nil {
		return nil
	}
	return c.Marks.Tags
}

// Refs are the branches, remote branches, HEAD and tags on the commit.
func (c Commit) Refs() []CommitRef {
	if c.Marks == nil {
		return nil
	}
	return c.Marks.Refs
}

// ChangeID is jj's name for the change, "" in a Git repository.
func (c Commit) ChangeID() string {
	if c.JJ == nil {
		return ""
	}
	return c.JJ.ChangeID
}

// OperationID names a jj operation log entry.
func (c Commit) OperationID() OperationID {
	if c.JJ == nil {
		return ""
	}
	return c.JJ.OperationID
}

// JJWorkspace is the workspace a jj operation ran in.
func (c Commit) JJWorkspace() string {
	if c.JJ == nil {
		return ""
	}
	return c.JJ.JJWorkspace
}

// JJDescription is the whole description jj holds.
func (c Commit) JJDescription() string {
	if c.JJ == nil {
		return ""
	}
	return c.JJ.JJDescription
}

// commitFields is Commit without its methods, to encode the fields it has.
type commitFields Commit

// commitJSON is a commit as saved files hold it: every field beside the others,
// as before some moved into Marks and JJ.
type commitJSON struct {
	commitFields
	Tags          []string
	Refs          []CommitRef
	ChangeID      string
	OperationID   OperationID
	JJWorkspace   string
	JJDescription string
}

// MarshalJSON writes the fields flat.
func (c Commit) MarshalJSON() ([]byte, error) {
	return json.Marshal(commitJSON{commitFields: commitFields(c), Tags: c.Tags(), Refs: c.Refs(),
		ChangeID: c.ChangeID(), OperationID: c.OperationID(), JJWorkspace: c.JJWorkspace(), JJDescription: c.JJDescription()})
}

// UnmarshalJSON reads what MarshalJSON writes.
func (c *Commit) UnmarshalJSON(data []byte) error {
	var saved commitJSON
	if err := json.Unmarshal(data, &saved); err != nil {
		return err
	}
	*c = Commit(saved.commitFields)
	c.Marks = commitMarks(saved.Tags, saved.Refs)
	c.JJ = nil
	if extra := (CommitJJ{saved.ChangeID, saved.OperationID, saved.JJWorkspace, saved.JJDescription}); extra != (CommitJJ{}) {
		c.JJ = &extra
	}
	return nil
}
