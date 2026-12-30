package sshworkspace

import (
	"bytes"
	"context"
	"os"
	"strings"
	"time"
)

// listDirScript prints one record per entry of the directory it runs in: a type
// letter and the name, ended by NUL so that any name is safe. It uses only
// POSIX shell built-ins, so no program is started per entry and nothing depends
// on GNU find or ls. A name a glob did not match is not an entry and is skipped.
//
//	d directory   L symbolic link (to anything)   f any other entry
const listDirScript = `for f in .[!.]* ..?* *; do
  if [ -L "$f" ]; then t=L
  elif [ -d "$f" ]; then t=d
  elif [ -e "$f" ]; then t=f
  else continue; fi
  printf '%s%s\0' "$t" "$f"
done`

// ReadDirFast lists a remote directory. A server's SFTP service builds a long
// listing line for every entry (looking up user and group names), which for a
// folder of tens of thousands of entries takes seconds; one shell command
// returns the names in a fraction of that. The result matches ReadDirContext
// in what callers use: the name, whether it is a folder, whether a link. When
// the command cannot run or its output is not understood, SFTP does the work.
func (c *Client) ReadDirFast(ctx context.Context, remotePath string) ([]os.FileInfo, error) {
	if err := c.ready(); err != nil {
		return nil, err
	}
	cleaned, err := cleanRemotePath(remotePath)
	if err != nil {
		return nil, err
	}
	var stdout, stderr bytes.Buffer
	result, runErr := c.RunStreaming(ctx, ExecOptions{Dir: cleaned, Stdout: &stdout, Stderr: &stderr}, "sh", "-c", listDirScript)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, ctxErr
	}
	if runErr == nil && result.ExitCode == 0 {
		if entries, ok := parseListedEntries(stdout.Bytes()); ok {
			return entries, nil
		}
	}
	return c.sftp.ReadDirContext(ctx, cleaned)
}

func parseListedEntries(output []byte) ([]os.FileInfo, bool) {
	var entries []os.FileInfo
	for len(output) > 0 {
		end := bytes.IndexByte(output, 0)
		if end < 0 {
			return nil, false // cut short: do not trust a partial listing
		}
		record := output[:end]
		output = output[end+1:]
		if len(record) < 2 {
			return nil, false
		}
		name := string(record[1:])
		if name == "." || name == ".." || strings.Contains(name, "/") {
			return nil, false
		}
		var mode os.FileMode
		switch record[0] {
		case 'd':
			mode = os.ModeDir
		case 'L':
			mode = os.ModeSymlink
		case 'f':
		default:
			return nil, false
		}
		entries = append(entries, listedEntry{name: name, mode: mode})
	}
	return entries, true
}

// listedEntry is what a listing line knows: a name and a kind.
type listedEntry struct {
	name string
	mode os.FileMode
}

func (e listedEntry) Name() string       { return e.name }
func (e listedEntry) Size() int64        { return 0 }
func (e listedEntry) Mode() os.FileMode  { return e.mode }
func (e listedEntry) ModTime() time.Time { return time.Time{} }
func (e listedEntry) IsDir() bool        { return e.mode.IsDir() }
func (e listedEntry) Sys() any           { return nil }
