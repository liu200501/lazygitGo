package forge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
)

// One entry the app cannot read, as after a server changed a field, must not
// take the whole list with it: the others are listed, and the page says which
// were left out.

// skippedEntries gathers the entries a page left out, by their numbers; 0 for
// one whose number could not be read either.
type skippedEntries struct {
	mu      sync.Mutex
	numbers []int
}

type skippedKey struct{}

func withSkipped(ctx context.Context) (context.Context, *skippedEntries) {
	skipped := &skippedEntries{}
	return context.WithValue(ctx, skippedKey{}, skipped), skipped
}

func skippedOf(ctx context.Context) *skippedEntries {
	skipped, _ := ctx.Value(skippedKey{}).(*skippedEntries)
	return skipped
}

// add does nothing where nobody gathers them.
func (s *skippedEntries) add(numbers ...int) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.numbers = append(s.numbers, numbers...)
}

// list has every number once, as some lists are read from their start for each
// page.
func (s *skippedEntries) list() []int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return JoinSkipped(nil, s.numbers)
}

func (s *skippedEntries) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.numbers)
}

// JoinSkipped adds the entries more left out to those known, each number once.
// Those without one cannot be told apart, and all count.
func JoinSkipped(known, more []int) []int {
	var joined []int
	seen := map[int]bool{}
	for _, numbers := range [][]int{known, more} {
		for _, number := range numbers {
			if number == 0 || !seen[number] {
				seen[number] = true
				joined = append(joined, number)
			}
		}
	}
	return joined
}

// CountSkipped has the reads made with ctx gather the entries they leave out.
// count is how many there were, once they are done.
func CountSkipped(ctx context.Context) (gathering context.Context, count func() int) {
	gathering, skipped := withSkipped(ctx)
	return gathering, skipped.count
}

// partialList is a JSON list, anywhere in an answer, without the entries that
// do not fit.
type partialList[T any] struct {
	items []T
	// total is how many entries the server sent.
	total int
	// left are the numbers of those left out, and why is what was wrong with one.
	left []int
	why  error
}

func (l *partialList[T]) UnmarshalJSON(data []byte) error {
	*l = partialList[T]{}
	err := json.Unmarshal(data, &l.items)
	if err == nil {
		l.total = len(l.items)
		return nil
	}
	l.items = nil
	var entries []json.RawMessage
	if json.Unmarshal(data, &entries) != nil {
		return err
	}
	l.total, l.why = len(entries), err
	for _, entry := range entries {
		var item T
		if json.Unmarshal(entry, &item) == nil {
			l.items = append(l.items, item)
		} else if number, listed := entryNumber(entry); listed {
			l.left = append(l.left, number)
		}
	}
	return nil
}

// missed is a SkippedError where some were left out, and nil otherwise.
func (l *partialList[T]) missed() error {
	if len(l.left) == 0 {
		return nil
	}
	return &SkippedError{Count: len(l.left), Err: l.why}
}

// listed is the list as a page of its own, with what is left out told to ctx's
// skippedEntries. It fails where nothing could be read: then the server speaks
// another language, and an empty list would be a lie. A lone entry is only left
// out where that is told.
func (l *partialList[T]) listed(ctx context.Context) ([]T, error) {
	skipped := skippedOf(ctx)
	if l.why != nil && len(l.items) == 0 && (l.total > 1 || skipped == nil) {
		return nil, fmt.Errorf("decode the hosting server's answer: %w", l.why)
	}
	skipped.add(l.left...)
	return l.items, nil
}

// decodeList reads such a page. count is how many the server sent, for paging.
func decodeList[T any](ctx context.Context, data []byte) (items []T, count int, err error) {
	var list partialList[T]
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, 0, err
	}
	items, err = list.listed(ctx)
	return items, list.total, err
}

// decodePart reads a list that is a part of something, which can be shown
// without it: what could be read comes beside the error.
func decodePart[T any](data []byte) ([]T, error) {
	var list partialList[T]
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, err
	}
	return list.items, list.missed()
}

// SkippedError says that some entries of a list were left out, as the app could
// not read what the server said of them.
type SkippedError struct {
	Count int
	Err   error
}

func (e *SkippedError) Error() string {
	return fmt.Sprintf("%d entries could not be read: %v", e.Count, e.Err)
}

func (e *SkippedError) Unwrap() error { return e.Err }

// misfit says that an answer was read but for fields of another type than the
// app knows, which are left empty.
func misfit(err error) bool {
	var field *json.UnmarshalTypeError
	return errors.As(err, &field)
}

// addUnread notes a part that could not be read, or not all of it. A server
// that has no such part says so, which is not a failure.
func addUnread(parts []UnreadPart, part string, err error) []UnreadPart {
	if err == nil || serverLacks(err) {
		return parts
	}
	// A part may be made of several lists.
	if more, ok := err.(*SkippedError); ok {
		for i := range parts {
			if before, ok := parts[i].Err.(*SkippedError); ok && parts[i].Part == part {
				parts[i].Err = &SkippedError{Count: before.Count + more.Count, Err: before.Err}
				return parts
			}
		}
	}
	return append(parts, UnreadPart{part, err})
}

// entryNumber is the number people know an entry by, or 0. listed is false for
// the pull requests GitHub has among the issues, which are not missed there.
func entryNumber(entry json.RawMessage) (number int, listed bool) {
	var fields map[string]json.RawMessage
	if json.Unmarshal(entry, &fields) != nil {
		return 0, true
	}
	if pull, ok := fields["pull_request"]; ok && string(pull) != "null" {
		return 0, false
	}
	for _, name := range []string{"number", "iid", "_number", "id"} {
		if value, ok := fields[name]; ok {
			// Another id is not the number, so the first there decides.
			if json.Unmarshal(value, &number) != nil {
				number = 0
			}
			break
		}
	}
	return number, true
}
