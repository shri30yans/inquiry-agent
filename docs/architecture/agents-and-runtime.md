# Agents and runtime

## Drafts, versions and activation

An Agent has editable draft fields and a monotonically increasing revision. Updates use the revision to reject stale edits. Publishing snapshots the name, guidance (`instructions`), safety rules, allowed tool names, qualification fields and current published knowledge versions into `agent_versions`, then appends an activation record. Database triggers make versions and activation records immutable. Rollback appends a new activation pointing at an existing version. A handling policy requiring an Agent must reference a published snapshot; production candidates carry that version snapshot.

Qualification fields are optional, unique keys matching lowercase letters/digits/underscore (starting with a letter), at most 20 fields, labels 1–100 runes, and types `text`, `email`, `phone`, `number`, or `choice`; each has a required flag. The Agent runtime can request configured fields through the website contact-capture path.

## Tools and ports

The runtime registry currently contains `knowledge_search`, `contact_lookup`, `update_contact_field`, `request_contact_fields`, `create_or_update_lead`, and `handoff_to_human`. A published Agent snapshot limits calls to its `allowed_tools`. Each call has a JSON schema, authorization check, tenant and conversation context, and a stable request ID. Runtime-owned `ContactTools`, `LeadTools`, `KnowledgeSearch`, and contact-request ports are wired by `internal/app`; runtime does not import those domain implementations.

Model backends implement the provider-neutral `runtime.Model` port and are chosen by `LLM_PROVIDER`: an OpenAI-compatible adapter, and an Amazon Bedrock Converse adapter that uses the standard AWS credential chain. The Bedrock adapter enforces the reply JSON Schema through the API (`outputConfig`) on the final answer and leaves tool turns unconstrained. Tools return results and evidence to the loop; a model response does not itself establish that a tool side effect succeeded.

## Limits and evidence

Agent generation has at most 8 model/tool-loop steps, 20 seconds per model or tool call, an 85-second loop total timeout, and a 90-second generation context. Input history selection also uses the configured model token budget. One source message is claimed immediately before generation; the claim is checked for staleness and fenced by its persisted lease. Generation failures are recorded, with at most three draft attempts per message.

Tool evidence records `requested`, `executed`, then `confirmed`, `unknown`, or `failed`. Unknown or failed tool outcomes force handoff; the model may not claim an unconfirmed action succeeded. Automatic reply eligibility is a deterministic disposition check over reply intent, channel/policy, current state and evidence. Answers based on knowledge must cite retrieved items and are rechecked against current published versions before send. Ambiguous, unsafe, refused, or context-truncated suggestions go to review/handoff rather than relying on model confidence.

## Reply pipeline

One function, `agents.Service.Run`, serves both live drafting and the test lab, so the test lab is the real agent by construction.

1. **Generate.** The bounded tool loop returns one JSON reply under `runtime.ReplySchema`: an `reply_intent`, and the reply as ordered **segments** of kind `courtesy`, `fact` or `question`. A `fact` segment cites an approved knowledge `entry_id` and an exact `quote` from it. The customer-visible text is derived from the segments. Output that does not satisfy the schema, from any backend, is held as raw text for a person.
2. **Structural checks** (`grounding.go`, deterministic). Every quote is word for word in the cited entry that was retrieved for this message; every number, link and address in a segment appears in its quote or in the customer's own words; courtesy lines carry no numbers, links or promises; at most one question and never a request for secrets; an answer states at least one fact.
3. **Claim verifier** (`verifier.go`, a second model call under its own schema, run only for a reply that could be sent and passed step 2). It judges each fact against its quote and flags commitments the quote does not make. A missing, failed or incomplete verdict holds the reply. `LLM_VERIFIER_MODEL` selects a different model from the writer.
4. **Disposition** (`disposition.go`, pure). Only a reply that passes every check, a clarification that passes the structural checks, or the policy's fixed handoff message is queued for sending; everything else is stored as a held draft with a reason code. Model confidence is never consulted. Incomplete or cross-thread history forces human review.

Each draft stores a `grounding` record (segments, findings, checks, verdicts, hold reason). The model writes no text that is sent as a handoff: `team_followup` always sends the policy's configured message.

Structural checks cannot see a fact that loses a qualification its quote contains ("Refunds are available" quoting "within 14 days"); that is what the verifier is for, and its independence from the writer is the main residual risk.

## Test mode and knowledge

Agent test mode (`Service.Test`, used by the test lab) accepts a message with optional earlier turns and a saved-draft or live version, retrieves published workspace knowledge, runs the same `Run` pipeline with `Simulated=true`, evaluates it as if the policy sent automatically, and returns the full outcome: segments, sources, every check, the tool trace and the decision. It does not persist the scenario result. Tool adapters use simulation behavior to avoid real side effects. It is a code path, not evidence of external provider or customer validation.

Initial knowledge retrieval searches only published, non-expired items in the same workspace and returns at most four ranked facts. The runtime `knowledge_search` tool returns at most three chunks. The agent context repository caps and ranks earlier history separately (up to 64 recent and 64 relevant prior candidates, each bounded by 16 KiB); current inbound text remains included. Unanswered questions produced by an Agent response are recorded by normalized question key with repeat counts; active duplicates are coalesced, and a dismissed question can be logged again.
