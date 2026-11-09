# Implementation status

This page separates code that exists from work not present in the inspected repository. It is not a delivery schedule.

## Done in code

- Modular API and worker composition under `internal/app`, with account-scoped channel, inbox, handling, contacts, leads, knowledge, Agent, analytics and message-rule services.
- Message rules with drafts, simulation, publishing, execution and run records. These are bounded message-triggered rules, not a general-purpose workflow engine.
- Website visitor messaging, hosted widget, origin checks, signed host identity claims, configurable contact capture, reset/revocation and channel diagnostics.
- Email IMAP/SMTP and WhatsApp Cloud adapter paths, reply reservation and provider delivery-state recording.
- Agent draft/version/activation history, bounded tool runtime, simulated test mode, knowledge evidence checks and unanswered-question records.
- Outbound webhook endpoint configuration and durable delivery attempts.
- Teammate presence (heartbeat and Available/Away) used by handoff and contact capture.
- Opt-in “Email me this conversation” and emailed offline replies through the transactional outbox (no resume link; no live SES or SMTP delivery exercised).

## In progress / partial foundations

- **Workflow runtime beyond message rules:** persisted workflows and runs plus message-rule execution exist; generalized workflow graph nodes, durable waits and broad trigger/action runtime are not present.
- **Analytics:** a workspace analytics read service and UI exist. Event-based analytics are not built; current metrics are database-derived queries.
- **Provider and deployment readiness:** provider adapters and configuration code exist, but live provider verification has not been recorded here.

## Not built

- Event-based analytics and event-derived metrics.
- Native HubSpot adapter.
- WhatsApp echo takeover detection.
- Knowledge URL import; `source_url` is stored as metadata, but the current code has no URL fetch/import or ingestion pipeline.
- Real-provider verification, customer interviews and customer pilots.
- General workflow runtime beyond the existing message-rule behavior.
