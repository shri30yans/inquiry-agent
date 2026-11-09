# Problem analysis

Facts below cite the existing verified research (see [competitor-analysis](competitor-analysis.md), [review-insights](review-insights.md)). **Documented** = official docs; **Marketed** = vendor claim; **Inferred** and **Proposed** are our judgments.

## Customer problems the reference products address

| Problem | Crisp | respond.io | Inquiry approach (Proposed) |
| --- | --- | --- | --- |
| Messages arrive in many places | Marketed: shared inbox across channels | Documented: contacts and channels in one inbox | One conversation model across Website, Email, WhatsApp |
| Agents lack customer context | Marketed: CRM view in support | Documented: contact sidebar and history in inbox | Reuse the Contacts API beside the thread; no second profile store |
| Repetitive questions drain staff | Marketed: Hugo AI agent, knowledge | Documented: AI agents, knowledge sources, testing | Exact known answers first, then optional AI from approved knowledge |
| Teams must hand off safely | Marketed: handoff to humans | Documented: assignment, comments, takeover | Human takeover blocks AI replies; private notes never reach customers |
| Operators cannot verify AI or automation | Detailed Hugo test flow unverified | Documented: test panel; roadmap asks for evidence log and regression tests | Draft, test, publish, rollback with cited sources (Wave 1 Slice A) |
| Returning visitors lose their chat | Documented: session continuity with backend-signed identity | Unverified | Persistent resume credential and verified assertion (Slice B) |

## Where each shortcoming sits

- **Product design:** unclear ownership of automation vs AI vs policy (fixed by one Handling model); missing visibility of AI follow-ups and sources.
- **Operational:** mobile sync/attachment complaints, plan limits, pricing. These need live evaluation; not an architecture finding.
- **Architectural risk, independently tested:** duplicate ingestion, out-of-order events, double sends after provider timeout, AI answering after human takeover, cross-tenant leakage, stale drafts after config change. Each has a named test in `docs/testing/verification.md`.

## Decision

Keep the Go modular monolith, PostgreSQL, Supabase auth and React. Evidence from the audit does not justify a service split. Prioritize verifiability (tests, evidence, rollback) over channel count.
