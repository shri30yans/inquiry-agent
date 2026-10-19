# Frontend architecture

The web client is one Vite application with React 19, React Router, TanStack Query, Tailwind CSS 4, and shadcn/ui primitives. `apps/web/src/app/main.tsx` composes the query client, theme provider, router, and global Sonner host. The landing page remains a separate Vite HTML entry; `/app/*` is the authenticated product shell.

## Structure and imports

- `app/` owns route composition, session scoped layout, primary navigation, and global commands.
- `features/<area>/` owns screen behavior, feature API calls, and feature tests.
- `shared/ui/` owns shadcn primitives and reusable presentational pieces.
- `shared/lib/` owns small framework and formatting helpers; `shared/api/` owns the HTTP boundary.
- Imports flow from app to features to shared. A feature may import only its own files, `shared`, and the cross-cutting `features/session`, `features/members`, and `features/saved-views` modules. Features never import one another. Shared modules never import app or feature code. Pages that compose multiple features belong in `app/pages` or `app/routes`; reusable data contracts and hooks used across features belong in `shared`.
- ESLint enforces these boundaries with `no-restricted-imports` in `apps/web/eslint.config.js`, including aliases and relative sibling-feature paths. Keep the rule enabled without file-level disables.

The canonical product navigation is the shadcn `Sidebar`, with Work, Customers, Configure, and Insights groups. Feature pages may have compact section tabs or local panels, but not a second primary navigation. The global command palette opens with Cmd/Ctrl+K, navigates to product destinations, and submits conversation searches to the inbox URL query. The workspace identity comes from the authenticated session, not route parameters.

## UI and theme

`components.json` configures shadcn generation into `src/shared/ui`. `src/shared/styles/theme.css` defines semantic light and dark tokens, Tailwind mappings, typography, radii, focus styles, and reduced motion behavior. `ThemeProvider` applies system, light, or dark mode and persists the user's choice in local storage. Components use semantic tokens such as `bg-background`, `text-foreground`, `border-border`, and `ring-ring`.

Sonner is mounted once in the app root. Server state uses TanStack Query; forms use the existing React Hook Form and Zod stack where applicable. No additional global state library is used.

## Route and data boundaries

Routes live in `app/router.tsx`; feature route elements load lazily. Feature API modules call `shared/api/client.ts`, which owns authentication and response parsing. TanStack Query owns remote cache lifecycle. URL search parameters own shareable filters and selected periods. Session context provides the account scope to feature hooks.

## Migration status

The application shell and theme now use Tailwind and shadcn primitives. Feature areas are being rebuilt in later steps. Until then, existing feature modules still consume the former shared UI exports and CSS modules; they remain isolated to those feature areas so the Foundation can typecheck without rewriting feature internals. Delete each remaining import as its owning area is rebuilt; do not add new consumers of the transitional exports.
