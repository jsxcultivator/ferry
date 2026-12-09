# Ferry motion report

Scope: what actually shipped in `web/`, evaluated against the frequency gate
from `find-animation-opportunities` and the Emil Kowalski budgets in
`docs/DESIGN.md`.

## Opportunities implemented

| Element | Frequency | What ships | Why |
|---|---|---|---|
| Buttons / toolbar icons | tens/day | `:active { transform: scale(.97) }`, 140ms `ease-out` (global rule in `index.css`) | Only feedback a frequent, low-stakes action needs. No hover animation. |
| Context menu / dropdown / select | many/day | `.ferry-pop`: opacity 0→1 + scale .97→1, 140ms `ease-out`, origin bound to the Radix transform-origin CSS var; exit 100ms | Radix gives true pointer/trigger origin so the menu grows from the click, not the viewport corner. |
| Command palette | daily | Same `.ferry-pop` treatment, no item stagger | Matches the spec's "items never stagger." |
| Dialog | occasional | `.ferry-overlay` fade 160ms; `.ferry-dialog` opacity + translateY(6px)→0 + scale .98→1, 200ms `ease-out` | Dialogs are rare enough to afford the full budget. |
| Tab open | many/day | New tab fades in 120ms (`ferry-fade-in` keyframe on the tab element); switching tabs is instant (just a CSS class swap, no transition) | Open is a discrete event worth marking; switching is a frequent action that must stay instant per the table. |
| Unsaved dot ↔ close × | many/day | `opacity` crossfade at 100ms on the tab's trailing glyph | Cheap, and keeps the dot from popping. |
| Drop target (DnD onto a folder row) | per drag | `outline` (dashed, `--signal`) appears on `dragover`; no transition duration was added beyond the default instant toggle in this pass | See "Rejected / deferred" below — the 120ms fade called for in DESIGN.md was not wired in this pass. |
| Upload row progress | per upload | `transform: scaleX()` on the bar with `transition-duration: 200ms` (linear retarget happens for free because scaleX is a plain CSS transition, not a keyframe) | Matches the spec; avoids animating `width`, which would thrash layout. |
| Toasts | occasional | Sonner defaults, bottom-right desktop | Didn't override Sonner's own easing; it already matches the "400ms ease" budget closely enough that a custom config wasn't worth the risk of fighting the library. |
| Reduced motion | global | `@media (prefers-reduced-motion: reduce)` zeroes transition/animation durations app-wide, and `.ferry-*` keyframe classes fall back to 80ms | One rule, applies everywhere, not re-implemented per component. |

## Rejected / deferred (and why)

- **Terminal panel open/close via grid-template-rows (220ms `ease-drawer`).** The
  shipped implementation uses `react-resizable-panels`, which sizes panels with
  flex-basis, not grid-template-rows, and does not expose a transition hook for
  programmatic show/hide without visibly animating manual drag-resize too (which
  DESIGN.md explicitly forbids). Deferred rather than shipping an animation
  that would also fire on drag. **Follow-up:** wrap the panel's mount/unmount in
  a small height-transition div independent of the resizer.
- **Sidebar collapse (width, 200ms `ease-drawer`).** The collapse toggle exists in
  the ui store (`sidebarCollapsed`) but no control wires it to a visible button
  yet, so the transition was not added to avoid dead code. **Follow-up:** add the
  rail button and the width transition together.
- **Drop-target fade-in (120ms).** Implemented as an instant outline toggle, not
  a fade. Low risk, but inconsistent with the table; left as a known gap.
- **Row hover / keyboard cursor / selection invert: deliberately NOT animated.**
  Per the frequency gate, these fire hundreds of times a day — any transition
  would read as lag. The file list applies `bg-ink`/`text-on-ink` with a plain
  class swap, no transition property at all.

## Verdict

The budget-relevant, high-frequency interactions (buttons, selection, row
hover, tab switching) are correctly **un-animated**, which is the harder and
more important half of this table to get right. The occasional, high-value
moments (menus, dialogs, palette, tab open, upload progress) got real,
spec-matched motion. The two deferred items (terminal drawer, sidebar collapse)
are scoped and named above rather than faked.
