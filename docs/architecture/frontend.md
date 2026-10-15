# Frontend

`apps/web` is one TypeScript project built with Vite. It produces two entry
points from one design system:

| URL       | Entry                 | Purpose                                           |
|-----------|-----------------------|---------------------------------------------------|
| `/`       | `index.html`          | Public site. Plain HTML and CSS so it is indexable and fast. |
| `/app/*`  | `app/index.html`      | Signed-in React application.                      |

In production the Go API serves the compiled `dist/` directory through
`internal/web`: hashed assets are cached immutably, HTML revalidates, and any
`/app/...` path without a file extension receives the application shell so
client routes deep-link. In development `make web-dev` runs Vite, which
proxies `/api` to the Go process (`INQUIRY_API_ORIGIN`, default
`http://localhost:8080`).

## Stack

- React 19, React Router (data router, lazy routes), TanStack Query for server state.
- Tailwind for shared primitives and the application shell, CSS Modules for feature layouts, and global tokens in `src/shared/styles/tokens.css`.
- `lucide-react` icons; self-hosted DM Sans (UI) and Bricolage Grotesque (display).
- Vitest and Testing Library; ESLint with `typescript-eslint` strict type-checked rules.

## Layout and dependency direction

```text
src/
  app/        composition: entry, router, query client, shell, navigation
  features/   one folder per product area (inbox, pipeline, channels, ...)
  shared/     feature-agnostic code: api client, ui kit, hooks, formatting, styles
  test/       Vitest setup and test helpers (not shipped)
```

Imports flow `app → features → shared`. `shared` never imports a feature.
Features may import `features/session` (session and workspace context) and the
small cross-cutting modules `features/members`, `features/saved-views` (its
`api.ts` and the generic `SavedViewsBar`, which owns `SaveViewDialog`),
`features/templates` and `features/channels/api.ts`. Otherwise features do not
import each other; link between them with routes.

When two features need the same piece, move it down rather than copying it:
feature-agnostic UI goes in `shared/ui`, hooks and helpers in `shared/lib`, and
something tied to one product concept (such as saved views) becomes a small
cross-cutting feature module listed above.

## Feature module conventions

A feature folder contains:

- `api.ts` — response and request types that mirror the Go JSON contract
  exactly (snake_case field names, nullable fields typed `| null`), a
  `xxxKeys` query-key factory scoped by workspace id, plain request functions
  that take `workspaceId` first, and small `useXxx` hooks around TanStack Query.
- `XxxPage.tsx` (or `XxxSettings.tsx`) — the routed screen, exported by name.
- Focused components in their own files with a sibling `.module.css`.
- Tests next to the code (`*.test.ts[x]`) for logic and important interactions.
  Feature-specific fixtures may live in the feature (`fixtures.ts`).

Rules:

- Every tenant request passes the workspace through `inWorkspace(workspaceId)`.
  Never read the workspace from anywhere except `useWorkspace()`.
- Server state lives in TanStack Query. Mutations invalidate the queries they
  affect; do not copy server data into component state except as form drafts.
- Build markup with JSX only. No `innerHTML`, no `dangerouslySetInnerHTML`.
- Use the shared kit before writing new primitives:
  - `shared/ui`: `Button`, `IconButton`, `ButtonLink` (a router link with
    button styles, for actions that navigate), `TextField`, `TextAreaField`,
    `SelectField` (each accepts a `ref`; `SelectField` can `hideLabel`),
    `CheckboxField`, `Dialog`, `ConfirmDialog`, `FormError` (a form-level
    `role="alert"` message; field errors go on the field), `Page`, `Panel`,
    `Stat` and `StatList`, `Badge`, `EmptyState`, `ErrorState`,
    `LoadingState`, `useToast`.
  - `shared/lib`: formatting (`format.ts`), `useNow` (a clock that ticks for
    countdowns), `useDebouncedValue`, and `useDraftText` (local text for an
    input whose committed value lives in the URL).
  - `shared/styles/motion.module.css`: the `spin` animation.
- Every query has a loading, error (with retry) and empty state. Empty states
  say what belongs there and how to add it.
- Report action outcomes with `useToast`; keep the action's verb ("Publish" →
  "Published").
- Hide or disable management controls for roles that cannot use them
  (`canManage(role)`), but never rely on that for security; the API enforces
  permissions.
- Copy states only what the product actually does. Do not imply automation,
  sending or syncing that the backend does not perform.
- Routes, not component state, decide what is open: a selected conversation,
  contact or workflow is a URL segment so it survives refresh and can be shared.

## Tests

`src/test/setup.ts` is the Vitest setup file: it registers the jest-dom
matchers, polyfills `<dialog>` `showModal`/`close` for jsdom, and after each
test unmounts and restores stubbed globals. Do not repeat any of that in a test
file. Shared helpers:

- `src/test/render.tsx`: `renderInWorkspace(ui, { role, path })` for screens
  that read no route params besides the workspace,
  `renderRoute(routePath, url, ui, { role })` for screens that do (it returns the router; `currentUrl(router)` reads the
  location), plus `WORKSPACE_ID` and `workspaceUrl(path)`. Both wrap the
  element in a fresh `QueryClient`, `ToastProvider` and `WorkspaceContext`.
- `src/test/mockApi.ts`: `mockApi(routes)` stubs `fetch` with handlers keyed
  `"METHOD /api/path"` (unknown routes answer 404); `stubFetch(respond)` takes
  one responder for every request. Both return the recorded requests, with
  JSON bodies parsed; `findRequest(requests, method, path)` picks one out.

## Commands

```sh
make web-dev     # Vite dev server with API proxy
make web-check   # typecheck, lint, unit tests
make web-build   # production build into apps/web/dist
```
