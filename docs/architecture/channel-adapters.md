# Channel adapter design

The application connects one conversation platform to email and messaging
providers. Provider code belongs behind adapters; application services own
accounts, credential storage, inbox persistence, authorization and automation.

## Shape

```text
HTTP/API and worker
        |
        +-- email.Provider
        |     +-- email.Synchronizer   (polling inbound)
        |     +-- email.Sender
        |
        +-- messaging.Provider
              +-- messaging.WebhookVerifier (push inbound)
              +-- messaging.Sender
              +-- messaging.MediaFetcher

integrations.Catalog owns provider registration and discovery only.
The API webhook boundary verifies WhatsApp signatures; inbox owns persistence
and message normalization.
```

Email and WhatsApp share provider identity and catalog mechanics, but their
messages and delivery rules differ. Keep their channel contracts typed and
separate. A conversation/automation service can translate either channel's
events into the platform's inbox model. Adapters do not write to the database
and do not decide what to reply.

## Adding a custom provider

“Custom adapter” means a Go implementation linked into the API or worker. It
does not mean loading arbitrary customer code or letting a customer-supplied URL
make server-side requests.

1. Choose the channel contract (`email` or `messaging`). Add a new channel
   contract only when the provider cannot reasonably fit either one.
2. Implement the base `Provider` interface and only the operations the provider
   supports, such as `Sender`, `Synchronizer`, `WebhookVerifier` or
   `MediaFetcher`.
3. Keep provider settings in that adapter's settings type. Pass credentials
   separately; never place tokens in settings or log them.
   For email, implement the provider-neutral inbox/outbox setup translator and
   direction-specific connection checks. Do not make the browser understand
   provider setting names.
4. Declare its capabilities with `email.DeclareProvider` or
   `messaging.DeclareProvider`, register its factory with
   `email.RegisterProvider` or `messaging.RegisterProvider`, and link its
   package from the API/worker composition root. A provider that is not linked
   into a binary is unavailable in that binary.
5. Translate provider events to the platform inbox model at the application
   boundary. Preserve provider event IDs so ingestion can be idempotent.

For example, a custom chat provider declares what it can do and registers its
constructor from its package:

```go
func init() {
	if err := messaging.DeclareProvider("custom_chat", messaging.Capabilities{
		Push: true,
	}); err != nil {
		panic(err)
	}
	if err := messaging.RegisterProvider("custom_chat", func(deps messaging.Deps) (messaging.Provider, error) {
		return New(deps), nil
	}); err != nil {
		panic(err)
	}
}
```

The provider package must also be imported by the binary that should serve it;
registration does not make an adapter available to binaries that do not link it.

The shared catalog validates the channel/provider identity returned by a
factory. Capabilities remain channel-specific because “push”, “read receipt”,
“email threading” and “message template” do not mean the same thing across
channels.

## Ownership rules

- **Adapter:** provider protocol, request validation, retries
  safe at the transport layer, response parsing and secret-free errors.
- **Application service:** account lookup, credential decryption, deduplication,
  database transactions, webhook event persistence and authorization.
- **Automation:** decides whether an event merits a reply and creates a draft or
  send request. It never reaches into provider code directly.

This keeps new providers local: an adapter implements a small channel contract
and registers itself; it does not add provider branches throughout the
application.

## Current WhatsApp ingress

`services/api` exposes `GET /healthz` and, when both Meta webhook secrets are
configured, `GET`/`POST /webhooks/whatsapp`. The webhook handler verifies the
subscription challenge or request signature, then delegates decoding to the
linked WhatsApp adapter. `internal/inbox` resolves each provider phone-number
id to a tenant account and commits the provider event, conversation and message
transactionally. The worker polls email accounts and creates optional assistant
drafts; all outbound sends originate from an authorized staff request.
