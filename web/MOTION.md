# Ferry motion report

Scope: what actually shipped in `web/`, evaluated against the frequency gate
from `find-animation-opportunities` and the Emil Kowalski budgets in
`docs/DESIGN.md`. Updated for the round-3 polish pass across all four
frontend workers (shell/mobile, files, search/editor, terminal).

## Opportunities implemented

| Element | Frequency | What ships | Why |
|---|---|---|---|
| Buttons / toolbar icons | tens/day | `:active { transform: scale(.97) }`, 140ms `ease-out` (global rule in `index.css`) | Only feedback a frequent, low-stakes action needs. No hover animation. |
| Context menu / dropdown / select | many/day | `.ferry-pop`: opacity 0→1 + scale .97→1, 140ms `ease-out`, origin bound to the Radix transform-origin CSS var; exit 100ms | Radix gives true pointer/trigger origin so the menu grows from the click, not the viewport corner. |
| Command palette | daily | Same `.ferry-pop` treatment (opacity + scale .98→1, 160ms), no item stagger; groups are Go to / Actions / Bookmarks / Recent, with platform-aware (⌘/Ctrl) keyboard hints | Matches the spec's "items never stagger." |
| Tooltips | hundreds/day (hover) | Radix `delayDuration={400}` on first hover, `skipDelayDuration={300}` on the shared `TooltipProvider` so a second tooltip within 300ms opens instantly | Matches the "400ms first, instant within 300ms" rule without custom CSS — Radix's own instant-reopen mechanics handle it. |
| Dialog (Settings, delete/conflict/properties confirms, mobile sheet) | occasional | `.ferry-overlay` fade 160ms; `.ferry-dialog` opacity + translateY(6px)→0 + scale .98→1, 200ms `ease-out`; mobile `MobileSheet` additionally slides up from `translateY(100%)` over 200ms | Dialogs are rare enough to afford the full budget. The mobile sheet reuses the same Radix Dialog primitive so focus-trap/escape/overlay behavior is free. |
| Sidebar collapse (Ctrl/Cmd+B) | occasional | `.ferry-sidebar { transition: width 200ms var(--ease-drawer) }` on the docked desktop sidebar's wrapper, toggled only by the rail button / shortcut — never during a drag, because this sidebar has no resize handle | Implements the follow-up noted in the previous pass: a dedicated rail button now exists (`PanelLeft` icon) and the transition landed with it. |
| Terminal panel open/close | occasional | A `ferry-terminal-animating` class is added to the `react-resizable-panels` `PanelGroup` for a 220ms window around the open/close toggle only (`AppShell`'s `toggleTerminal`); `.ferry-terminal-animating > [data-panel] { transition: flex-grow/flex-basis 220ms var(--ease-drawer) }`. The class is removed after the window, so manual drag-resize (which re-renders every frame) is never caught by the transition | Implements the previous pass's named follow-up exactly: a transition class toggled only around the discrete open/close action, independent of the resizer's per-frame updates. |
| Tablet sidebar overlay | occasional | Scrim fades in 120ms (`ferry-fade-in`); the overlay panel itself has no slide transition (deferred — see below) | New in this pass: tablet (768–1023px) gets a collapsible overlay sidebar instead of a docked one. |
| Mobile screen transitions (full-screen editor/preview, bookmarks/recent overlay, search panel) | occasional | `ferry-screen-in` keyframe: opacity + translateY(8px)→0, 160ms `ease-out` | New keyframe for the mobile full-screen pattern introduced this pass; kept inside the existing duration budget for "occasional" transitions. |
| Mobile FAB menu | occasional | Scrim fade 120ms; each action chip fades in with a small stagger offset (20ms per item, capped at 3 items) | The FAB's own expand/rotate uses the global button `:active` scale plus a 140ms rotate transition; the 3-item action list is short enough that a slight stagger reads as a fan-out rather than visual noise — a deliberate, bounded exception to "no stagger," scoped to this one 3-item menu, not the command palette. |
| Tab open | many/day | New tab fades in 120ms (`ferry-fade-in` keyframe on the tab element); switching tabs is instant (just a CSS class swap, no transition) | Open is a discrete event worth marking; switching is a frequent action that must stay instant per the table. |
| Unsaved dot ↔ close × | many/day | `opacity` crossfade at 100ms on the tab's trailing glyph | Cheap, and keeps the dot from popping. |
| Drop target (DnD onto a folder row) | per drag | `outline` (dashed, `--signal`) appears on `dragover`; no transition duration was added beyond the default instant toggle in this pass | Unchanged from the previous pass — still deferred, see below. |
| Upload row progress | per upload | `transform: scaleX()` on the bar with `transition-duration: 200ms` (linear retarget happens for free because scaleX is a plain CSS transition, not a keyframe); completion tick crossfades in via `ferry-fade-in` 160ms | Matches the spec; avoids animating `width`, which would thrash layout. |
| Toasts | occasional | Sonner defaults, bottom-right desktop | Didn't override Sonner's own easing; it already matches the "400ms ease" budget closely enough that a custom config wasn't worth the risk of fighting the library. |
| Reduced motion | global | `@media (prefers-reduced-motion: reduce)` zeroes transition/animation durations app-wide, and `.ferry-*` keyframe classes fall back to 80ms | One rule, applies everywhere, not re-implemented per component. |

## Rejected / deferred (and why)

- **Tablet sidebar overlay slide-in.** Shipped as an instant mount + scrim
  fade, not a translateX slide. DESIGN.md doesn't specify a duration for this
  tablet-only pattern (it's new this round), and an instant panel keeps it
  consistent with "no animation for the frequent act of opening/closing a
  contextual panel while browsing" — this toggle can happen many times per
  session as a user flips between Explorer/Bookmarks/Recent. **Follow-up:** if
  usage shows it reading as a jump-cut, add a 160ms translateX matching the
  dialog budget.
- **Drop-target fade-in (120ms).** Still an instant outline toggle, not a
  fade. Low risk, carried over from the previous pass as a known gap.
- **Row hover / keyboard cursor / selection invert: deliberately NOT
  animated.** Per the frequency gate, these fire hundreds of times a day — any
  transition would read as lag. The file list applies `bg-ink`/`text-on-ink`
  with a plain class swap, no transition property at all.
- **FAB action list stagger.** Noted above as a bounded exception to "items
  never stagger" — scoped to a 3-item, rarely-opened mobile menu, not reused
  anywhere else. If this reads as precious in review, drop the per-item delay
  and it degrades gracefully to a single 140ms fade.

## Verdict

The budget-relevant, high-frequency interactions (buttons, selection, row
hover, tab switching, tooltip re-open) are correctly **un-animated or
instant-after-first-hover**, which is the harder and more important half of
this table to get right. The occasional, high-value moments (menus, dialogs,
palette, tab open, upload progress, sidebar collapse, terminal panel
open/close, the new mobile full-screen transitions) got real, spec-matched
motion, including the two items the previous pass explicitly deferred
(terminal drawer, sidebar collapse) — both landed this round with the exact
mechanism the earlier report proposed: a transition class scoped to the
discrete toggle, never to continuous drag/resize. The one remaining gap
(drop-target fade) is named rather than faked, and the tablet overlay's lack
of a slide is a judgment call documented above, not an oversight.
