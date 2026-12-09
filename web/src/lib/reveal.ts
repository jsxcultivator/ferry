// Tiny cross-tab channel: SearchPanel calls requestReveal(path, line) right
// before opening a content-match result in the editor; EditorPane consumes
// it once mounted for that path and scrolls/selects the matched line. Kept
// as a plain module (not a store) since it's a one-shot handoff, not state.
const pending = new Map<string, number>()

export function requestReveal(path: string, line: number) {
  pending.set(path, line)
}

export function consumeReveal(path: string): number | undefined {
  const line = pending.get(path)
  if (line !== undefined) pending.delete(path)
  return line
}
