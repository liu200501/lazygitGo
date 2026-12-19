package repository

import (
	"container/heap"
	"context"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jesseduffield/lazygit/pkg/commands/oscommands"
)

// CommitHistoryOrderPage returns the requested part of CommitHistoryOrder's
// exact ordering without retaining an index of the repository's whole history.
// It still walks the history to honor global committer-time ordering, but the
// memory is bounded by offset+limit rather than the number of matching commits.
func (s *gitSession) CommitHistoryOrderPage(ctx context.Context, revision string, from, to time.Time,
	search CommitHistorySearch, offset, limit int) ([]string, error) {
	if offset < 0 || limit <= 0 {
		return nil, fmt.Errorf("invalid commit history page: offset %d, limit %d", offset, limit)
	}
	return s.commitHistoryOrder(ctx, revision, from, to, search, offset, limit)
}

type historyOrderEntry struct {
	hash     string
	time     int64
	sequence uint64
}

// historyOrderWorstFirst keeps the least useful retained entry at the root.
// Newer timestamps are better; equal timestamps keep Git's original order.
type historyOrderWorstFirst []historyOrderEntry

func historyEntryWorse(a, b historyOrderEntry) bool {
	if a.time != b.time {
		return a.time < b.time
	}
	return a.sequence > b.sequence
}

func (h historyOrderWorstFirst) Len() int           { return len(h) }
func (h historyOrderWorstFirst) Less(i, j int) bool { return historyEntryWorse(h[i], h[j]) }
func (h historyOrderWorstFirst) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *historyOrderWorstFirst) Push(value any) {
	*h = append(*h, value.(historyOrderEntry))
}
func (h *historyOrderWorstFirst) Pop() any {
	old := *h
	last := len(old) - 1
	value := old[last]
	old[last] = historyOrderEntry{}
	*h = old[:last]
	return value
}

func (s *gitSession) scanCommitHistoryOrder(ctx context.Context, command *oscommands.CmdObj,
	pinned []string, offset, limit int) ([]string, error) {
	wanted := offset + limit
	keep := max(0, wanted-len(pinned))
	entries := make(historyOrderWorstFirst, 0, keep)
	var sequence uint64
	var parseErr error
	err := command.RunAndProcessLines(func(line string) (bool, error) {
		seconds, hash, ok := strings.Cut(line, " ")
		if !ok {
			return false, nil
		}
		timestamp, err := strconv.ParseInt(seconds, 10, 64)
		if err != nil {
			parseErr = fmt.Errorf("read commit history timestamp: %w", err)
			return true, nil
		}
		entry := historyOrderEntry{hash: hash, time: timestamp, sequence: sequence}
		sequence++
		if slices.Contains(pinned, hash) || keep == 0 {
			return false, nil
		}
		if len(entries) < keep {
			heap.Push(&entries, entry)
		} else if historyEntryWorse(entries[0], entry) {
			entries[0] = entry
			heap.Fix(&entries, 0)
		}
		return false, nil
	})
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if parseErr != nil {
		return nil, parseErr
	}
	sort.SliceStable(entries, func(i, j int) bool {
		if entries[i].time != entries[j].time {
			return entries[i].time > entries[j].time
		}
		return entries[i].sequence < entries[j].sequence
	})
	ordered := make([]string, 0, min(wanted, len(pinned)+len(entries)))
	ordered = append(ordered, pinned...)
	for _, entry := range entries {
		ordered = append(ordered, entry.hash)
	}
	if len(ordered) > wanted {
		ordered = ordered[:wanted]
	}
	if offset >= len(ordered) {
		return nil, nil
	}
	return ordered[offset:min(offset+limit, len(ordered))], nil
}
