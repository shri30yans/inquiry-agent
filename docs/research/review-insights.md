# Review insights

Evidence, dates, links and limits are in [customer-review research](../audits/2026-10-15/customer-review-research.md) and the [respond.io roadmap analysis](../audits/2026-10-15/respondio-deep-dive.md). G2, Capterra and Trustpilot returned access-denied responses, so coverage is partial and not representative. Do not infer churn rates.

| Reported issue (source) | Class | Inquiry response |
| --- | --- | --- |
| Mobile lag, real-time data not syncing (respond.io app reviews, 2024-2025) | Operational | Inbox uses visible-tab polling; no push claim. Real-time transport is a later decision. |
| Agents appear offline after disconnect (Chatwoot, Product Hunt, 2022) | Architectural risk | Test reconnect and stale-state recovery. |
| Chatbot limits and no response on unmatched answer (Crisp, Product Hunt, 2023) | Product design | Unmatched or unsafe messages always follow human/alert handling. |
| Wrong batch delete (Crisp, Product Hunt, 2023) | Product design | Confirm dialogs naming the exact affected items. |
| No visibility of AI follow-ups or source evidence (respond.io roadmap) | Product design | Test panel and cited sources shown to staff; no hidden reasoning. |
| Context window forgets earlier answers (respond.io roadmap) | Architectural | Customer facts stored on the contact, not only in prompt history. |
| No regression check after prompt edits (respond.io roadmap) | Product design | Versioned agents, scenario test, rollback. |
| Migration loses WhatsApp history (respond.io roadmap) | Operational | Deferred; flag as import gap. |
