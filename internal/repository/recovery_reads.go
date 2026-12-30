package repository

import (
	"crypto/sha1"
	"crypto/sha256"
	"fmt"
	"strconv"
	"strings"
	"sync"
)

// recoveryReads keeps what one Undo has read of its recovery points. A point is
// named by the hash of its content, so reading it again can only give the same
// bytes, yet the steps of an Undo each asked for it anew: two points were read
// eight times. Only those immutable objects are kept here. HEAD, refs, the index
// and the files are read again by every check, and the reads end with the Undo.
type recoveryReads struct {
	mu          sync.Mutex
	commits     map[string]string
	archives    map[string]*workspaceRepositoryArchive
	permissions map[string][]byte
	commonDir   string
}

// keepRecoveryReads starts keeping reads until the returned function is called.
// The caller holds the checkout's mutation lock.
func (s *gitSession) keepRecoveryReads() func() {
	s.recoveryReads.Store(&recoveryReads{
		commits:     make(map[string]string),
		archives:    make(map[string]*workspaceRepositoryArchive),
		permissions: make(map[string][]byte),
	})
	return func() { s.recoveryReads.Store(nil) }
}

// keptRead returns what slot holds for a full object ID, or reads and keeps it.
// Without an Undo in progress it only reads. Failures are never kept.
func keptRead[T any](s *gitSession, slot func(*recoveryReads) map[string]T, hash string, read func() (T, error)) (T, error) {
	reads := s.recoveryReads.Load()
	if reads == nil || !fileRecoveryOID(hash) {
		return read()
	}
	reads.mu.Lock()
	value, ok := slot(reads)[hash]
	reads.mu.Unlock()
	if ok {
		return value, nil
	}
	value, err := read()
	if err == nil {
		reads.mu.Lock()
		slot(reads)[hash] = value
		reads.mu.Unlock()
	}
	return value, err
}

// recoveryCommit is the text of a recovery point's commit.
func (s *gitSession) recoveryCommit(hash string) (string, error) {
	return keptRead(s, func(r *recoveryReads) map[string]string { return r.commits }, hash, func() (string, error) {
		return s.gitText("cat-file", "commit", hash)
	})
}

// recoveryBlobBatch bounds how many blobs one process hands over at once.
const recoveryBlobBatch = 256

// readFileRecoveryBlobs is readFileRecoveryBlob for many objects, with one
// process for a batch of them instead of two for each. Every payload is checked
// against its object ID here.
func (s *gitSession) readFileRecoveryBlobs(oids []string) (map[string][]byte, error) {
	blobs := make(map[string][]byte, len(oids))
	var wanted []string
	for _, oid := range oids {
		if !fileRecoveryOID(oid) {
			return nil, fmt.Errorf("invalid blob object id")
		}
		if _, listed := blobs[oid]; !listed {
			blobs[oid] = nil
			wanted = append(wanted, oid)
		}
	}
	for len(wanted) > 0 {
		batch := wanted[:min(len(wanted), recoveryBlobBatch)]
		wanted = wanted[len(batch):]
		stdout, stderr, err := s.cmd.New([]string{"git", "cat-file", "--batch"}).SetStdin(strings.Join(batch, "\n") + "\n").RunWithOutputs()
		if err != nil {
			return nil, fmt.Errorf("read blobs: %w: %s", err, strings.TrimSpace(stderr))
		}
		output := []byte(stdout)
		for _, oid := range batch {
			size, payload := -1, output
			for i, b := range output {
				if b == '\n' {
					fields := strings.Fields(string(output[:i]))
					if len(fields) == 3 && fields[0] == oid && fields[1] == "blob" {
						if size, err = strconv.Atoi(fields[2]); err != nil {
							size = -1
						}
					}
					payload = output[i+1:]
					break
				}
			}
			if size < 0 || len(payload) <= size || payload[size] != '\n' {
				return nil, fmt.Errorf("read blob %s: it is missing or damaged", oid)
			}
			if gitBlobID(payload[:size], len(oid)) != oid {
				return nil, fmt.Errorf("blob %s content does not match its object id", oid)
			}
			blobs[oid], output = payload[:size:size], payload[size+1:]
		}
	}
	return blobs, nil
}

// gitBlobID names content as Git does, in the repository's hash algorithm:
// SHA-256 when its object IDs are 64 digits long, SHA-1 otherwise.
func gitBlobID(content []byte, digits int) string {
	hash := sha1.New()
	if digits == sha256.Size*2 {
		hash = sha256.New()
	}
	fmt.Fprintf(hash, "blob %d\x00", len(content))
	hash.Write(content)
	return fmt.Sprintf("%x", hash.Sum(nil))
}

// objectKinds asks one process what each object is; one that is not there has
// an empty kind.
func (s *gitSession) objectKinds(oids []string) ([]string, error) {
	if len(oids) == 0 {
		return nil, nil
	}
	output, err := s.cmd.New([]string{"git", "cat-file", "--batch-check"}).SetStdin(strings.Join(oids, "\n") + "\n").RunWithOutput()
	if err != nil {
		return nil, err
	}
	lines := strings.Split(strings.TrimSuffix(output, "\n"), "\n")
	if len(lines) != len(oids) {
		return nil, fmt.Errorf("expected %d objects, got %d", len(oids), len(lines))
	}
	kinds := make([]string, len(oids))
	for i, line := range lines {
		if fields := strings.Fields(line); len(fields) == 3 && fields[0] == oids[i] {
			kinds[i] = fields[1]
		}
	}
	return kinds, nil
}

// verifyWorkspaceObjects checks that the blobs an index names, and the commits
// that refs name, are in the repository.
func (s *gitSession) verifyWorkspaceObjects(entries []workspaceIndexEntry, refs map[string]string) error {
	var oids, names []string
	for _, entry := range entries {
		// A submodule entry names a commit of the submodule's own repository,
		// which this repository does not hold; only blob payloads are checked.
		if entry.Mode != "160000" {
			oids, names = append(oids, entry.OID), append(names, entry.Path)
		}
	}
	blobs := len(oids)
	for _, oid := range refs {
		oids = append(oids, oid)
	}
	// One process for all: one `cat-file -t` for each index entry made every
	// parse spawn thousands of processes.
	kinds, err := s.objectKinds(oids)
	if err != nil {
		return fmt.Errorf("saved index payloads could not be verified: %w", err)
	}
	for i, kind := range kinds {
		if i < blobs && kind != "blob" {
			return fmt.Errorf("saved index payload for %q is missing or not a blob", names[i])
		}
		if i >= blobs && kind != "commit" {
			return fmt.Errorf("workspace operation ref target is unavailable")
		}
	}
	return nil
}

// validFullRefName applies the rules of `git check-ref-format` to a full ref
// name, without a process for each branch.
func validFullRefName(name string) bool {
	if !strings.Contains(name, "/") || strings.HasSuffix(name, ".") || strings.Contains(name, "..") || strings.Contains(name, "@{") {
		return false
	}
	for i := 0; i < len(name); i++ {
		if name[i] <= ' ' || name[i] == 0x7f || strings.IndexByte("~^:?*[\\", name[i]) >= 0 {
			return false
		}
	}
	for _, part := range strings.Split(name, "/") {
		if part == "" || strings.HasPrefix(part, ".") || strings.HasSuffix(part, ".lock") {
			return false
		}
	}
	return true
}
