# Product information architecture

The signed-in app has one account-scoped shell. Primary navigation follows the teammate's job, while section navigation reveals the controls for People, Assistant, and Settings. Product URLs do not expose account IDs.

## Primary navigation

| Item | Route | Purpose |
| --- | --- | --- |
| Today | `/app` | What needs attention and the current account overview. |
| Inbox | `/app/inbox` | Customer conversations, with Needs attention as an Inbox view. |
| People | `/app/people` | Customer profiles; Leads is a view within People. |
| Assistant | `/app/assistant` | Rules, reply behavior, escalations, agents, knowledge, and reusable replies. |
| Channels | `/app/channels` | Connected entry points and channel-specific setup. |
| Insights | `/app/insights` | Conversation performance and outcomes. |
| Settings | `/app/settings/team` | Teammates, roles, and invitations. |

The desktop rail is icon-first by default and can be pinned open. The mobile bar keeps Today, Inbox, and People visible; More opens Assistant, Channels, Insights, and Settings. Workspace selection appears in the top bar only when the session has multiple memberships. Availability, appearance, and sign-out live in top-bar menus.

## Section navigation

| Area | Section | Route |
| --- | --- | --- |
| People | People | `/app/people` |
| People | Leads | `/app/people/leads` |
| Assistant | Overview | `/app/assistant` |
| Assistant | Rules | `/app/assistant/rules` |
| Assistant | Reply behavior | `/app/assistant/policies` |
| Assistant | Escalations | `/app/assistant/escalations` |
| Assistant | Agents | `/app/assistant/agents` |
| Assistant | Knowledge | `/app/assistant/knowledge` |
| Assistant | Replies | `/app/assistant/replies` |
| Settings | Team | `/app/settings/team` |

The Inbox's Conversations and Needs attention links remain views inside Inbox. Assistant rules and escalation controls are reachable from the Assistant section navigation, so their routes do not need primary-rail items.

## Routed pages

| Route | Page or behavior |
| --- | --- |
| `/app/login` | Sign in |
| `/app/signup` | Create account |
| `/app/join` | Accept invitation |
| `/app/forgot-password` | Request password recovery |
| `/app/reset-password` | Set a recovered password |
| `/app` | Today |
| `/app/inbox/:conversationId?` | Inbox list and optional selected conversation |
| `/app/inbox/attention` | Needs-attention queue within Inbox |
| `/app/people` | People list |
| `/app/people/:contactId` | People list with the selected contact profile |
| `/app/people/leads` | Leads view within People |
| `/app/channels` | Channel management |
| `/app/channels/:channelId/handling` | Channel handling assignment |
| `/app/channels/:channelId/install` | Website installation and identity setup |
| `/app/channels/:channelId/widget` | Website widget appearance |
| `/app/assistant` | Assistant overview |
| `/app/assistant/rules/:workflowId?` | Message rules and optional selected rule |
| `/app/assistant/policies/:policyId?` | Reply behavior and optional selected policy |
| `/app/assistant/agents/:agentId?` | Agents and optional selected agent |
| `/app/assistant/escalations` | Escalation settings |
| `/app/assistant/knowledge` | Knowledge items |
| `/app/assistant/replies` | Saved email replies and approved WhatsApp templates |
| `/app/insights` | Conversation insights |
| `/app/settings/team` | Teammates and invitation links |
| `*` | Not found |

The old `/app/contacts`, `/app/pipeline`, `/app/handling/*`, `/app/analytics`, and `/app/settings/saved-replies` paths were removed when their destinations moved into the new canonical areas. No redirects or aliases are defined.
