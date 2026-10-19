# Inquiry design system

One owner: `apps/web/src/shared/styles/theme.css`. Primitives live in `apps/web/src/shared/ui` (shadcn/ui on Tailwind CSS 4; generation settings in `apps/web/components.json`). Product code composes primitives and uses semantic tokens only. No literal colors, no second stylesheet system.

## Principles

1. **Humans are ink; machines are color.** Teammate and customer content, primary actions and navigation are neutral ink on warm paper. The single chromatic accent, `ai`, marks machine-authored work: drafts, suggestions, agent activity, traces. A reader can tell who authored anything at a glance, which is the product's trust promise.
2. **One meaning per color.** Brand, status and channel identity never share a hue role. Success, warning, info and destructive mean state only. WhatsApp's green therefore never competes with the brand.
3. **Quiet by default.** Hairline borders, flat surfaces, one elevation for cards and one for floating layers. Emphasis comes from type weight and spacing before color.
4. **Status needs words.** Every status pairs color with a label or icon.
5. **Valid by construction.** `theme.test.ts` fails the build if any foreground/surface pair drops below WCAG AA (4.5:1 text, 3:1 control boundaries and focus rings) in light or dark.

## Color roles

| Role | Tokens | Use |
| --- | --- | --- |
| Paper | `background`, `card`, `popover`, `sidebar` | Page, task surfaces, floating layers, app chrome. The sidebar is one step darker than the page so content reads as the focus. |
| Ink | `foreground`, `primary` (+ `-foreground`) | Text and the one primary action per view. Inverts in dark. |
| Quiet | `secondary`, `muted`, `accent` | Inactive fills, supporting text, hover and selected rows. |
| Machine | `ai`, `ai-foreground`, `ai-muted`, `ai-muted-foreground` | Agent and AI-authored content, focus ring, selection. |
| State | `success`, `warning`, `info`, `destructive` and `*-muted` + `*-muted-foreground` | Delivered/resolved, needs attention, informational, failed/consequential. |
| Private | `note-muted`, `note-muted-foreground` | Team-only notes. Never shown to customers and visually unlike any customer-visible message. |
| Lines | `border`, `input`, `ring` | Dividers; control boundaries (3:1); focus. |
| Data | `chart-1`…`chart-5` | Charts only, ordered for color-blind separation; always labeled directly or in a legend. |

Use Tailwind utilities (`bg-ai-muted text-ai-muted-foreground`), or `Badge` variants `ai | success | warning | info | note`. Never `bg-[#...]` or palette classes like `bg-slate-900`. The one exception is customer-chosen website widget colors, which are tenant data, not app theme.

## Palette

Cream paper, warm ink, one ultramarine signal. Light values: `background #f7f5ef`, `card #fffefb`, `secondary #efece3`, `border #dcd7c9`, `foreground/primary #14130f`, `ai #2f35ee`. Dark mode keeps the same roles on warm near-black with a lighter signal (`ai #8f93ff`). `info` is teal, not blue, so blue always means machine-authored. Change values only in `theme.css`; `theme.test.ts` fails if contrast drops.

## Type

Hanken Grotesk Variable for product UI (14px body) and for display headings, set at regular weight with tight tracking (`tracking-[-0.035em]`). Source Serif 4 Variable (`font-serif`) for editorial supporting copy on the public site. The system monospace stack (`font-mono`) for agent traces, IDs, code and eyebrow labels. Use Tailwind's type scale; do not add parallel size variables.

## Shape, elevation and motion

Radius scale: `sm` 6px (editorial frames and marketing buttons), `md` 8px (controls), `lg` 12px (cards, chat bubbles), `xl` 16px (large panels, widget frame). The public site favors square frames; the signed-in app favors `md`/`lg`. Elevation: `shadow-card` for resting surfaces, `shadow-pop` for menus, dialogs and sheets. Motion: `--duration-fast` 120ms, `--duration-base` 200ms, `--duration-slow` 400ms with `--ease-standard`. Motion explains cause and effect (a message arriving, a step completing); it is never decoration. `prefers-reduced-motion` removes it globally, and any autoplaying sequence also needs a visible pause control.

## Interaction states

- Hover: `accent` surface. Selected: `accent` surface plus a text or icon cue.
- Focus: 3px `ring` with 2px offset; never removed without an equivalent.
- Disabled: muted contrast and disabled semantics; explain why next to the control.
- Loading: keep the label, expose pending state; stable skeletons for pages.
- Errors: concise message beside the field or region; async errors announced through Sonner.

## Forms and dialogs

Every input has a programmatic label. Validate on submit with field-level errors and keep entered values after server errors. Dialogs have an accessible name, trap and restore focus, and close on Escape when safe. Destructive confirmation names the object and consequence.

## Responsive and accessible

Mobile-first; the sidebar becomes a labeled drawer under 900px; controls work at 390, 768 and 1280px with no page-level horizontal overflow. All actions work by keyboard, icon-only controls have names, and landmarks, headings, table headers and live regions are semantic.

## Not allowed

Hand-written stylesheets alongside Tailwind, legacy color aliases (`--green`, `--ink`, `--line`…), per-component radius or shadow values, or a second token file. `apps/web/src/landing/landing.css` is the last hand-written stylesheet and is deleted when the public site is rebuilt on Tailwind (see [rebuild brief](rebuild-brief.md)).
