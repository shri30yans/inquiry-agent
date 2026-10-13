package imapsmtp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	"github.com/zyphrlabs/inquiry-agent/internal/integrations/email"
)

// InitialSync implements email.Synchronizer.
//
// It ignores any stored position on purpose: the caller is asking for the whole
// folder, and decideSync reads a zero cursor as "no position yet", which selects
// the from-the-beginning path. SyncResult.Rebuilt therefore stays empty, because
// nothing was re-read; it was read for the first time.
func (a *Adapter) InitialSync(ctx context.Context, acct email.Account, creds email.Credentials, limit int, sink email.MessageSink) (email.SyncResult, error) {
	return a.synchronize(ctx, acct, creds, email.SyncCursor{}, limit, sink)
}

// SyncSince implements email.Synchronizer.
//
// The cursor is the caller's persisted position. When the folder reports a
// different UIDVALIDITY the run becomes a full re-read and reports a cursor
// reset, because every previously stored UID now describes a different mailbox.
func (a *Adapter) SyncSince(ctx context.Context, acct email.Account, creds email.Credentials, cursor email.SyncCursor, limit int, sink email.MessageSink) (email.SyncResult, error) {
	return a.synchronize(ctx, acct, creds, cursor, limit, sink)
}

// synchronize is the whole inbound path: dial, SELECT, decide, search, fetch,
// hand each message to the sink, advance.
//
// Cursor rule, and the reason the code looks cautious: the returned position is
// advanced only after the sink has accepted (or confirmed a duplicate of) that
// exact message, and a fetch that ended early rolls the position back to before
// its batch. Skipping a message loses a customer's reply permanently and nothing
// later notices; re-reading one is merely repeated work that the sink undoes by
// deduplicating. When in doubt, re-read.
func (a *Adapter) synchronize(ctx context.Context, acct email.Account, creds email.Credentials, cursor email.SyncCursor, limit int, sink email.MessageSink) (email.SyncResult, error) {
	var position imapCursor
	if cursor.Value != "" {
		if err := json.Unmarshal([]byte(cursor.Value), &position); err != nil {
			return email.SyncResult{}, fmt.Errorf("imapsmtp: account %s: invalid stored cursor: %w", acct.ID, err)
		}
	}
	lastUID := position.LastUID
	result := email.SyncResult{NewCursor: cursor}
	if sink == nil {
		return result, errors.New("imapsmtp: synchronization requires a MessageSink")
	}

	settings, err := resolveSettings(acct)
	if err != nil {
		return result, err
	}
	if err := requireIMAPHost(settings); err != nil {
		return result, err
	}
	if err := imapProfile.requireCredential(creds); err != nil {
		return result, connectionProblem(email.ProblemUnsupported, err.Error(), err)
	}

	sess, err := a.dial.dialIMAP(ctx, acct, settings, creds, a.deps.Limits)
	if err != nil {
		return result, err
	}
	defer func() { _ = sess.close() }()

	state, err := sess.selectMailbox(settings.Mailbox)
	if err != nil {
		return result, classifyTransportError(err, settings.Mailbox)
	}

	decision := decideSync(cursor, state.UIDValidity)
	result.CursorReset = decision.UIDValidityChanged()
	if decision.FullRebuild() {
		lastUID = 0
	}
	result.NewCursor = acceptedCursor(state.UIDValidity, lastUID)
	a.logSync(ctx, acct, decision, state)

	if decision.NothingLeft {
		return result, nil
	}

	uids, err := sess.searchUIDs(decision.StartUID)
	if err != nil {
		return result, classifyTransportError(err, state.Name)
	}
	// dropBelowUIDs is not redundant with the search: a server that answers a
	// UID <n>:* range with lower UIDs would re-deliver stored mail and, worse,
	// make the cursor move backwards.
	uids = dropBelowUIDs(sortAndDedupUIDs(uids), decision.StartUID)
	uids = capUIDs(uids, limit)

	fetchBatch := a.deps.Limits.MaxSyncBatch
	for _, batch := range splitBatches(uids, fetchBatch) {
		// Position to restore if this batch does not deliver what it asked for.
		resumePoint := lastUID

		msgs, fetchErr := sess.fetchMessages(batch, a.deps.Limits.MaxMessageBytes)
		for _, m := range msgs {
			ref := messageRef{Mailbox: state.Name, UIDValidity: state.UIDValidity, UID: m.UID}
			err := sink(ctx, a.parseMessage(m, ref))
			result.Fetched++
			switch {
			case err == nil:
				// Rebuilt counts only mail re-ingested because the folder changed
				// identity; a first sync stores messages for the first time.
				if decision.Mode == modeRebuild {
					result.Rebuilt++
				} else {
					result.Created++
				}
			case errors.Is(err, email.ErrDuplicate):
				result.Duplicates++
			default:
				return result, fmt.Errorf("imapsmtp: %s: sink: %w", providerMessageID(ref), err)
			}
			lastUID = m.UID
			result.NewCursor = acceptedCursor(state.UIDValidity, lastUID)
		}

		if fetchErr != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return result, ctxErr
			}
			// The messages above were stored, but the batch did not deliver
			// everything it asked for and the missing ones cannot be
			// distinguished from ones the server no longer has. Re-read the
			// whole batch on the next run.
			result.NewCursor = acceptedCursor(state.UIDValidity, resumePoint)
			return result, classifyTransportError(fetchErr, state.Name)
		}
	}

	stats := sess.unilateralCounts()
	if stats.Exists+stats.Expunge+stats.Fetch+stats.Mailbox > 0 {
		a.log(ctx, slog.LevelDebug, "mailbox changed during sync",
			slog.Uint64("exists", uint64(stats.Exists)),
			slog.Uint64("expunge", uint64(stats.Expunge)),
			slog.Uint64("fetch", uint64(stats.Fetch)),
		)
	}
	return result, nil
}

// logSync records which strategy the folder's identity forced. A rebuild is an
// operator-visible event: it means the mailbox was recreated server-side.
func (a *Adapter) logSync(ctx context.Context, acct email.Account, d syncDecision, state mailboxState) {
	level := slog.LevelDebug
	if d.Mode != modeIncremental {
		level = slog.LevelInfo
	}
	a.log(ctx, level, "email sync plan",
		slog.String("account_id", acct.ID),
		slog.String("mode", d.Mode.String()),
		slog.String("mailbox", state.Name),
		slog.Uint64("uidvalidity", uint64(state.UIDValidity)),
		slog.Uint64("start_uid", uint64(d.StartUID)),
		slog.String("reason", d.Reason),
	)
}
