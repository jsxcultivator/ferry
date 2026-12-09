# Ferry design system

## Subject, audience, job

**Subject:** the files on one Linux server, plus a shell on it.
**Audience:** developers who work in VS Code and a terminal all day and want neither a hosting panel nor a toy.
**Primary job:** find a file fast, act on it with confidence, and see the result immediately.

## Research (InspoMCP + references)

We queried InspoMCP (`recommend`, `search_screens`, `get_design_system`, `compare`) for Linear, Raycast and Vercel, plus dev-tool and IDE screens. The raw output is in `docs/research/inspo-*.md`. Findings:

- 79% of the dev-tool category Inspo measured is light paper with a grotesk sans. Linear, Raycast and Vercel all use a **4px base step**, a radius scale that tops out at **6–8px** for UI, 13–14px control text, and a monochrome palette in which colour is rare and meaningful.
- Linear's density comes from 13px controls, weight differences (510/590) instead of size jumps, and hairline separators. Raycast uses a monospaced face for shortcut chips and keeps its accent for the single primary action.
- VS Code / IDE pattern: an activity rail, a contextual sidebar, a tabbed editor area and a bottom panel. Users already know this layout, so Ferry keeps the skeleton and makes the skin its own.
- Desktop file managers (Finder, Nautilus, Dolphin): an inverted selection highlight, a path bar you can type into, spacebar quick-look, and drag-to-folder targets.

Skills applied: Anthropic **frontend-design** (token plan, defaults review, achromatic chrome for tool UIs), Emil Kowalski **emil-design-eng** (easing/duration budgets, press feedback, origin-aware popovers, no `scale(0)`, `transition` over keyframes), and **find-animation-opportunities** (frequency gate, list of what must *not* animate). Their source text is in `docs/research/`.

## Tokens

### Colour: achromatic chrome; ink shows state, and colour carries meaning

| Token | Light (default) | Dark | Use |
|---|---|---|---|
| `--paper` | `#FFFFFF` | `#1B1B1B` | content surfaces (list, editor) |
| `--shelf` | `#F3F3F3` | `#151515` | rail, sidebar, panel headers, status bar |
| `--well` | `#EAEAEA` | `#242424` | hover fill, inputs, chips |
| `--rule` | `#E0E0E0` | `#2E2E2E` | hairlines |
| `--ink` | `#161616` | `#EDEDED` | primary text, **selection fill**, active state |
| `--ink-2` | `#5B5B5B` | `#A3A3A3` | secondary text, metadata |
| `--ink-3` | `#8C8C8C` | `#6F6F6F` | tertiary, disabled, placeholders |
| `--on-ink` | `#FFFFFF` | `#141414` | text on selection |
| `--signal` | `#1747E6` | `#5C82FF` | focus ring, drop target, upload progress. Nothing else |
| `--danger` | `#C42B1C` | `#FF6B5E` | destructive confirm, errors |
| `--ok` | `#17804B` | `#4CC38A` | saved/uploaded tick, terminal "connected" dot |
| `--warn` | `#A15C00` | `#F0A73A` | unsaved dot, stale-file banner |

No gradients, no tinted greys, no coloured active tabs. File-type icons stay `--ink-2` line icons; folders use a filled glyph in `--ink`.

### Type

- **UI: Allo** (variable, OFL, self-hosted `AlloVariable.woff2`). It is Inter-derived, with tabular figures and a disambiguated `Il1`, and has a warmer voice than stock Inter, so the tool feels friendly without looking cute. Weights used: 420 (body), 560 (emphasis/headings), 650 (titles). `font-feature-settings: "tnum" on` in tables, plus `"ss02"` (I/l/1 disambiguation) app-wide because filenames are full of those characters.
- **Code: JetBrains Mono** (variable, OFL, `@fontsource-variable/jetbrains-mono`). It is used in the editor, the terminal, the path bar and the permission strings, and **only** there. Metadata such as size and date stays in Allo with tabular numbers, which keeps monospace from turning into decoration.
- Scale (px): 11.5 / 12.5 / **13** (base control) / 14 / 16 / 20. Line-height 1.45 body, 1.2 headings. Heading tracking −0.01em. Sentence case everywhere, no ALL-CAPS labels.

### Space, radius, depth

- 4px grid. Row height 30px (comfortable) or 26px (compact pref). Sidebar 248px, rail 48px, tab bar 36px, status bar 24px.
- Radius: 4px controls/chips, 6px menus/popovers, 8px dialogs. Rows and panels have **no radius**: they meet edge to edge, like an editor.
- Depth: surfaces separate by hairline only. Floating layers (menus, dialogs, palette, toasts) get one shadow: `0 1px 0 rgba(0,0,0,.04), 0 8px 24px -6px rgba(0,0,0,.18)` (dark: `0 0 0 1px #333, 0 12px 32px -8px rgba(0,0,0,.6)`).

### Motion (Emil budgets)

```
--ease-out:    cubic-bezier(0.23, 1, 0.32, 1)
--ease-in-out: cubic-bezier(0.77, 0, 0.175, 1)
--ease-drawer: cubic-bezier(0.32, 0.72, 0, 1)
```
| Element | Frequency | Motion |
|---|---|---|
| Buttons, toolbar icons | tens/day | `:active { scale(.97) }` 140ms ease-out. That is the only feedback |
| Row hover / keyboard cursor | hundreds/day | **none** (instant) |
| Selection invert | hundreds/day | **none** (instant) |
| Context menu / dropdown | many/day | opacity 0→1 + scale .97→1, 140ms ease-out, `transform-origin` = pointer/trigger (Radix `--radix-*-transform-origin`), exit 100ms |
| Command palette | daily | opacity + scale .98→1, 160ms; items never stagger |
| Dialog | occasional | overlay fade 160ms; panel opacity + translateY(6px)→0 + scale .98, 200ms ease-out |
| Terminal panel open/close | occasional | height via grid-template-rows, 220ms ease-drawer. Resizing by drag is never animated |
| Sidebar collapse | occasional | width 200ms ease-drawer |
| Tab open | many/day | new tab fades in 120ms. Tab switch is instant |
| Drop target | per drag | dashed `--signal` outline + 4% signal fill, 120ms fade |
| Upload row progress | per upload | `transform: scaleX()` on bar, 200ms linear retarget; completion: tick crossfades in 160ms, row auto-collapses after 4s |
| Toasts | occasional | sonner defaults (400ms ease), bottom-right desktop, top on mobile |
| Unsaved dot ↔ close × on tab | many/day | crossfade 100ms |

`@media (prefers-reduced-motion: reduce)` sets every duration to 0ms except opacity fades, which drop to 80ms. Nothing animates on load except the first-paint skeleton → content swap.

## Layout

```
┌──┬───────────────┬──────────────────────────────────────────────────────┐
│▣ │ Explorer      │ ▤ Files │ nginx.conf ● │ app.ts ×                     │ tab bar 36
│⌕ │ ▸ srv         ├──────────────────────────────────────────────────────┤
│★ │   ▾ www       │ ‹ › ⟳  /srv/www/app/public ▸ (path bar, typeable)  ⊞ ≡│ toolbar 40
│◷ │     ▸ app     ├──────────────────────────────────────────────────────┤
│>_│ Bookmarks     │ Name                      Size   Modified   Perms     │
│  │  ★ logs       │ ■ assets                    —    2 h ago   rwxr-xr-x │
│  │ Recent        │ ▓ index.html            4.2 KB   Dec 3     rw-r--r-- │ ← selected (ink fill)
│⚙ │               │   …virtualised…                                       │
│  │ disk ▕████▏62%├──────────────────────────────────────────────────────┤
│  │               │ Terminal  bash 1 ● │ bash 2 │ +        ⌄ ✕          │ resizable
│  │               │ $ _                                                   │
├──┴───────────────┴──────────────────────────────────────────────────────┤
│ ferry@vps-01 · / · 2 selected · 14.2 GB free                    ⌘K     │ status 24
└──────────────────────────────────────────────────────────────────────────┘
```
Content is left-aligned throughout. Numbers are right-aligned in their columns.

**Mobile (<768px):** the rail becomes a bottom bar (Files · Search · Terminal · More). The list uses two-line rows (name / size · date) and long-press selection, with a floating action button for Upload/New. The editor and terminal open full-screen. The terminal adds a key strip with Esc, Tab, Ctrl, Alt, ←↑↓→, |, ~ and /. The path bar collapses to the current folder name with a back chevron, and tapping it reveals the full crumbs.

## The one memorable thing

**The path bar.** It is a JetBrains Mono line that reads like a shell prompt (`/srv/www/app/public`). Each segment is a click target with a hover underline. Clicking empty space turns it into a text input with directory tab-completion: Tab completes, ↑/↓ cycles candidates, Enter navigates, Esc reverts. Developers already think in paths, and this control lets them type one.

The second signature is the **inverted ink selection** (solid `--ink` rows with `--on-ink` text). Desktop file managers use it, and SaaS kits avoid it.

Everything else stays quiet.

## Copy rules

Sentence case. Plain verbs. Each action keeps one name through the whole flow: "Delete 3 items" → toast "Deleted 3 items". Errors say what happened and what to do, for example: "Ferry can't write here. The folder belongs to root and Ferry runs as ferry. Change the owner or pick another folder." Empty folder: "This folder is empty. Drop files here or press N to create one."

## Defaults review (frontend-design pass 2)

- A warm cream background with a terracotta accent was rejected; Ferry uses pure white paper with neutral greys.
- A near-black background with an acid-green accent was rejected. Dark mode uses neutral #1B1B1B and the same restrained `--signal` blue.
- The SaaS card kit was rejected. Ferry has no cards; it uses edge-to-edge panes with hairlines, like an editor.
- Monospace labels everywhere were rejected. Monospace appears only where the content *is* code or paths.
- Arrows appended to buttons, ALL-CAPS eyebrows and middle-dot meta strings were rejected. The status bar keeps the `·` separator because it is a real list of independent facts, and the sidebar section headings ("Explorer") use sentence case at 12.5px/560.
