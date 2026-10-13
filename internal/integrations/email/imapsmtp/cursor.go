package imapsmtp

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"

	"github.com/zyphrlabs/inquiry-agent/internal/integrations/email"
)

// This file holds the arithmetic that decides what gets re-read from a mailbox.
// Everything here is pure, because the two failures it guards against are
// invisible when they happen and permanent afterwards:
//
//   - skipping mail. If the cursor advances past a message nobody stored, that
//     customer's reply is gone and nothing will ever fetch it again.
//   - duplicating mail. If the cursor does not advance, the next run re-reads
//     everything; that is survivable because the sink deduplicates, but it must
//     be a deliberate choice and not a bug.
//
// So the rule this package follows is: when in doubt, re-read.

// syncMode is the chosen synchronization strategy for one run.
type syncMode int

const (
	// modeFirstSync means the account has no stored position: read the folder
	// from the beginning.
	modeFirstSync syncMode = iota
	// modeIncremental means the stored cursor still describes this folder: read
	// only messages above it.
	modeIncremental
	// modeRebuild means the folder's UIDVALIDITY no longer matches the stored
	// cursor, so every previously known UID is meaningless and the folder must
	// be read from the beginning again.
	modeRebuild
)

// String implements fmt.Stringer for logs.
func (m syncMode) String() string {
	switch m {
	case modeFirstSync:
		return "first_sync"
	case modeIncremental:
		return "incremental"
	case modeRebuild:
		return "rebuild"
	default:
		return "unknown_mode"
	}
}

// syncDecision is the outcome of comparing a stored cursor with what the folder
// reports now.
type syncDecision struct {
	Mode syncMode
	// StartUID is the lowest UID this run should ask for. It is only meaningful
	// when NothingLeft is false.
	StartUID uint32
	// NothingLeft is true when the cursor already points past the highest
	// possible UID, so there is nothing this folder could ever return again.
	NothingLeft bool
	// Reason is a short human-readable explanation for logs and for the
	// provider_sync_state.detail column.
	Reason string
}

// FullRebuild reports whether the whole folder must be read.
func (d syncDecision) FullRebuild() bool { return d.Mode != modeIncremental }

// UIDValidityChanged reports whether a rebuild was triggered specifically by the
// folder changing identity, as opposed to simply never having been read.
func (d syncDecision) UIDValidityChanged() bool { return d.Mode == modeRebuild }

// decideSync compares the stored cursor against the folder's current
// UIDVALIDITY.
//
// A cursor with UIDValidity == 0 is treated as "no position", which is what the
// schema stores before the first successful sync (provider_sync_state.uidvalidity
// is NULL). A folder whose current UIDVALIDITY is 0 is anomalous but possible on
// hand-rolled servers; matching zeros therefore means "first sync", not
// "incremental", so the worst case is a re-read rather than a skipped mailbox.
func decideSync(cursor email.SyncCursor, seenUIDValidity uint32) syncDecision {
	seen := int64(seenUIDValidity)
	var position imapCursor
	if cursor.Value != "" {
		if err := json.Unmarshal([]byte(cursor.Value), &position); err != nil {
			return syncDecision{Mode: modeRebuild, StartUID: 1, Reason: "invalid cursor: reading the mailbox from the beginning"}
		}
	}

	switch {
	case position.UIDValidity == 0 && position.LastUID == 0:
		return syncDecision{
			Mode:     modeFirstSync,
			StartUID: 1,
			Reason:   "no stored cursor: reading the mailbox from the beginning",
		}
	case position.UIDValidity != seen:
		return syncDecision{
			Mode:     modeRebuild,
			StartUID: 1,
			Reason: fmt.Sprintf("UIDVALIDITY changed from %d to %d: every stored UID belongs to a "+
				"recreated mailbox and must be re-read", position.UIDValidity, seen),
		}
	case position.LastUID == math.MaxUint32:
		return syncDecision{
			Mode:        modeIncremental,
			NothingLeft: true,
			Reason:      "cursor already at the highest representable UID",
		}
	default:
		return syncDecision{
			Mode:     modeIncremental,
			StartUID: position.LastUID + 1,
			Reason:   fmt.Sprintf("resuming above UID %d", position.LastUID),
		}
	}
}

// acceptedCursor builds the position to persist after messages up to lastUID
// were handled by the sink.
func acceptedCursor(seenUIDValidity uint32, lastUID uint32) email.SyncCursor {
	encoded, _ := json.Marshal(imapCursor{UIDValidity: int64(seenUIDValidity), LastUID: lastUID})
	return email.SyncCursor{Value: string(encoded)}
}

type imapCursor struct {
	UIDValidity int64  `json:"uidvalidity"`
	LastUID     uint32 `json:"last_uid"`
}

// capUIDs bounds how many messages one run touches, so a mailbox with 40,000
// unread messages cannot monopolize a worker or a provider quota.
func capUIDs(uids []uint32, limit int) []uint32 {
	if limit <= 0 {
		return uids
	}
	if len(uids) <= limit {
		return uids
	}
	return uids[:limit]
}

// splitBatches groups uids into chunks of at most size. size <= 0 means one
// single chunk, which callers must not use for a live fetch: an unbounded UID
// list turns into an unbounded server response.
func splitBatches(uids []uint32, size int) [][]uint32 {
	if size <= 0 || len(uids) == 0 {
		if len(uids) == 0 {
			return nil
		}
		return [][]uint32{uids}
	}
	out := make([][]uint32, 0, (len(uids)+size-1)/size)
	for start := 0; start < len(uids); start += size {
		end := start + size
		if end > len(uids) {
			end = len(uids)
		}
		out = append(out, uids[start:end])
	}
	return out
}

// sortAndDedupUIDs returns uids ascending with duplicates removed.
//
// Servers may answer UID SEARCH with a set expressed as ranges, and a
// hand-rolled or proxied server can hand values back out of order. Sorting here
// is what makes the cursor monotonic: advancing to "the last UID processed" is
// only correct when the last one processed is the highest.
func sortAndDedupUIDs(uids []uint32) []uint32 {
	if len(uids) == 0 {
		return nil
	}
	out := make([]uint32, len(uids))
	copy(out, uids)
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return dedupeSortedUIDs(out)
}

// dedupeSortedUIDs removes duplicates from an ascending slice.
func dedupeSortedUIDs(s []uint32) []uint32 {
	out := s[:0]
	var prev uint32
	for i, v := range s {
		if i > 0 && v == prev {
			continue
		}
		prev = v
		out = append(out, v)
	}
	return out
}

// dropBelowUIDs keeps only UIDs >= min, which is the guard against a server that
// answers a bounded search with messages the cursor already passed. Trusting the
// server here would re-deliver old mail on every run; filtering here makes the
// invariant "the sink only sees new messages" local and checkable.
func dropBelowUIDs(uids []uint32, min uint32) []uint32 {
	out := make([]uint32, 0, len(uids))
	for _, u := range uids {
		if u >= min {
			out = append(out, u)
		}
	}
	return out
}
