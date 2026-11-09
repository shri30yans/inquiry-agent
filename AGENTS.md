# Repository guidance

## Canonical product paths

- Treat requested product redesigns as new flows and establish one canonical route, API contract, and persistence model.
- Do not add legacy routes, redirects, compatibility aliases, parallel settings stores, or fallback behavior for superseded product flows.
- Remove replaced implementations and update their callers, tests, and documentation in the same change.
- Treat handling behavior as a reusable account-owned policy. Multiple channels may use the same policy, and many-to-many assignments belong in a join table rather than on either entity.
- Keep channel-specific connection configuration on the channel account. Keep human/AI routing, deterministic FAQ handling, approval, handoff, and alert choices on the Handling policy; keep AI-specific identity, guidance, safety, and tools on an optional Agent.
- Resolve exactly one handling path per inbound message. A deterministic known-answer match runs before optional AI; unmatched or unsafe messages follow the policy's human/alert behavior. Never run assigned Agents in parallel by default.
- Preserve security, tenant-isolation, delivery-idempotency, and provider-safety invariants while removing obsolete product paths.

## Engineering standards (apply to every agent and every change)

- Fix root causes. No fallbacks, workarounds or defensive patches that hide a defect. When fixing a defect, also change the design so that class of defect cannot recur (schema constraint, single owner of the rule, valid-by-construction fixture).
- One canonical path per behavior. Do not keep two implementations, aliases or compatibility shims.
- Layering: transport (`internal/httpapi`) decodes, authorizes, calls a use case and encodes; it contains no SQL or business rules. Domain packages own their rules and their own repository. Adapters under `internal/integrations` implement ports declared by the domain that uses them. `internal/platform` stays a leaf. See `docs/architecture/blueprint.md`.
- Dependencies point inward. A domain needing another domain's behavior declares a small interface at the point of use; the composition root supplies the implementation.
- Idiomatic Go: small packages with meaningful names, explicit errors wrapped with context, `context.Context` first, no global mutable state, interfaces only where a real boundary exists.
- Small, readable functions: one job, one level of abstraction, early returns, few parameters, shallow nesting. Files stay focused (about 300 lines or fewer); packages have one reason to change.
- Names carry intent. Use typed constants for states instead of magic strings. Comments explain why and constraints, not what.
- Make invalid states unrepresentable: tenant-scoped composite keys, CHECK constraints and triggers for state machines, not only application checks.
- Frontend: shadcn/ui is the only component system; semantic theme tokens only; small components, server state in TanStack Query, feature folders import only from `shared`.
- Keep it simple. No speculative abstraction, configuration or generality beyond the current requirement.
- Never revert, stash, reset, checkout or commit the user's uncommitted changes. Migrations are additive and never edit an applied file.
- Migrations are numbered contiguously (the runner rejects gaps): always use the next free number from `ls migrations`, never reserve ranges.
