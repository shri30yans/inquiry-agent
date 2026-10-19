---
name: setup-email-autoreply
description: Use when the user wants a mailbox (give an email address) connected so Inquiry answers every new customer email automatically. Covers connecting, the Agent prompt, verifying with the sandbox, and diagnosing why a reply was or was not sent.
---

# Set up automatic email replies

Goal: given an email address, new customer email to it is answered automatically and safely.

## Do this

1. Confirm prerequisites: Postgres is up and migrated (`make migrate-up`), `.env` has `OPENAI_API_KEY`, `APP_ENCRYPTION_KEY`, Supabase values. Start `make run-api`, `make run-worker`, `make web-dev`.
2. Prove the pipeline first: `make test-email-flow`. If it fails, stop and fix that before touching a real mailbox.
3. In the app open `/app/setup/email`. The user enters the address and an app password. Never ask for, type, store or echo the password yourself; the user enters it.
4. The page creates the channel, verifies inbox and outbox, publishes the **Email autoresponder** Agent and assigns a `safe_auto` policy. If a step fails, read its message (`connectionError.ts` maps provider codes to remedies) and have the user fix and retry.
5. Have the user publish common answers in **Assistant, Knowledge**. Automatic answers are word-for-word copies of these entries.
6. Test: the user emails the mailbox from another address; a reply should arrive within about two poll intervals.

## The Agent prompt

Lives in `apps/web/src/features/autoreply/starter.ts`. The Agent answers in its own words; every fact must cite an approved entry and quote it. The reply is returned as typed segments (`courtesy`, `fact`, `question`) under `runtime.ReplySchema`. The prompt only asks for that format: the safety comes from the checks in `internal/agents` (`grounding.go`, `verifier.go`, `disposition.go`), so do not try to make the prompt do their job. Use the Test lab to see an agent's result before publishing.

## Diagnosing "no reply"

Check in order, each is a real gate:

1. Mail predates the connection (`is_live_inbound`): by design, never answered.
2. Policy `response_mode` is `human` or the mailbox has no default policy.
3. The Agent is unpublished, or the worker has no `OPENAI_API_KEY` (no Agent is built).
4. The draft is `skipped`: read `grounding.hold.code` on the draft (or the failed check in the Test lab). Typical codes: `quote_not_in_entry`, `new_fact` (a number or link not in the quote or the customer's message), `commitment`, `claim_not_supported` (verifier), `verifier_unavailable`, `invalid_reply`, `history_context`. Add or fix Knowledge, or adjust the prompt.
5. Sender is the mailbox itself, `no-reply`, list mail, or `Auto-Submitted`.
6. A teammate took over the conversation.
7. Send state `unknown`: an uncertain SMTP send is never retried automatically; reconcile it in the inbox.

## Do not

- Change the safety gates to get more replies sent.
- Add a second setup path or a CLI that duplicates the page.
- Claim the flow works against a real provider unless you ran it against one.
