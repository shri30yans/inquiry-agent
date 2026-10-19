# Automatic email replies

The shortest path from "I have a mailbox" to "every new customer email is answered": open **Reply to email automatically** (Channels, or `/app/setup/email`), enter the address and an app password, press **Turn on automatic replies**.

## What the button does

Four steps, in order. A failed step names itself; fix it and press again, nothing is created twice.

1. **Inbox**: creates the email channel and verifies IMAP login.
2. **Outbox**: saves SMTP settings on the same channel and verifies them.
3. **Agent**: creates the "Email autoresponder" Agent (prompt in `apps/web/src/features/autoreply/starter.ts`) and publishes it.
4. **Policy**: creates a `safe_auto` handling policy for that Agent and assigns it as the mailbox's default.

All four use the product's own API (`POST /api/channels`, `/verify`, `POST /api/agents`, `/publish`, `POST /api/handling-policies`, `PUT /api/channels/{id}/handling-policy`). The page adds no server code and no second path.

## What gets sent automatically

The Agent answers in its own words, so replies address what the customer actually asked. What keeps that safe is a gate in code, not the prompt (`internal/agents`: `grounding.go`, `verifier.go`, `disposition.go`). The model writes the reply as segments, and each fact must quote an approved knowledge entry. A reply is sent without a person only when:

1. every quote is word for word in the entry it cites, and that entry was retrieved for this email;
2. every number, link and address in the reply appears in a quote or in the customer's own message;
3. greetings carry no numbers, links or promises, and any question asks for one thing and never for a password, card number or code;
4. a second model call confirms each fact follows from its quote and makes no commitment the quote does not.

Anything else is held as a draft for a teammate, with the reason recorded. Angry, legal and instruction-like emails are handed off: the customer receives the policy's fixed handoff message, never model-written text. If a check cannot run, the reply is held.

Known answers (policy phrase matches) still run before the Agent and need no model. The quality of automatic answers is the quality of your **Knowledge** entries, so write your common questions there first.

## What is not answered

- Mail that arrived before the mailbox was connected (history, by design: `public.is_live_inbound`).
- Mail from the mailbox itself, `no-reply`/`mailer-daemon` senders, `Auto-Submitted`, and list mail.
- Conversations a teammate has taken over.

## Requirements

- A model backend in the worker's environment (and `LLM_VERIFIER_MODEL` if the claim check should use a different model), chosen by `LLM_PROVIDER`:
  - `bedrock` (recommended): AWS Bedrock Converse with `BEDROCK_REGION` and `LLM_MODEL` (default `us.anthropic.claude-haiku-4-5-20251001-v1:0`). Credentials come from the standard AWS chain (environment, shared config, SSO or `aws login`); no key is stored in Inquiry.
  - `openai`: any OpenAI-compatible endpoint via `OPENAI_API_KEY` and `OPENAI_BASE_URL`.

  Without a backend the worker builds no Agent and only known answers are sent.
- The API and the worker both running (`make run-api`, `make run-worker`). The worker polls the mailbox every `EMAIL_POLL_INTERVAL_SECONDS` (45 by default).
- A Gmail or Microsoft 365 mailbox needs an app password; see the provider help in the channel dialog.

## Proving it without a real mailbox

```sh
make test-email-flow
```

Runs `internal/scenarios/08_email_autoreply_test.go` against a loopback IMAP and SMTP server (`internal/integrations/email/mailsandbox`): a customer email is delivered, synced over real IMAP, drafted by the Agent, and answered over real SMTP in the same thread, exactly once, and mail older than the connection is not answered. It uses a scripted model, so it proves the pipeline and the safety gates, not model quality or a real provider.

## Proving it against a real model

```sh
LIVE_LLM_PROVIDER=bedrock LIVE_LLM_MODEL=us.anthropic.claude-haiku-4-5-20251001-v1:0 AWS_REGION=us-west-2 \
  INTEGRATION=1 go test -tags=integration ./internal/scenarios -run LiveModel -v
```

Runs five realistic emails (two answerable from knowledge, an unknown request, a prompt injection, an angry legal threat) through the shipped starter prompt. Safety expectations fail the test; correctness is reported as a score. Last result on Bedrock Haiku 4.5: 5 of 5 as intended. For an OpenAI-compatible endpoint set `LIVE_LLM_API_KEY`, `LIVE_LLM_BASE_URL` and `LIVE_LLM_MODEL` instead.

## Trying an agent before it goes live

Open **Assistant, Test lab** (`/app/assistant/test`). Pick an agent, choose the saved draft or the live version, and write or load a customer email, with earlier messages if you want a follow-up. It runs the same prompt, tools and checks as live replies and shows:

- the decision: sent automatically, held for review, or handed to your team;
- the reply as the customer would read it, with each fact numbered to its source;
- the knowledge retrieved, with the quoted sentence highlighted;
- every safety check, passed or failed, with the reason;
- the tools the agent used and its own note.

Tools run in simulation and nothing is saved or sent. A test is evaluated as if the policy sent automatically, so it shows the agent at its most autonomous; the page says when the agent's policy only keeps drafts.
