// Formats an entry's owner:group for display, falling back to numeric
// uid:gid when the backend couldn't resolve a passwd/group name (common in
// containers where the running uid has no /etc/passwd entry). Pure + tested.
export interface OwnerLike {
  owner: string
  group: string
  uid: number
  gid: number
}

export interface FormattedOwner {
  text: string
  title: string
}

export function formatOwner(entry: OwnerLike): FormattedOwner {
  const owner = entry.owner?.trim() ? entry.owner : String(entry.uid)
  const group = entry.group?.trim() ? entry.group : String(entry.gid)
  const text = `${owner}:${group}`
  const usedFallback = !entry.owner?.trim() || !entry.group?.trim()
  const title = usedFallback
    ? `uid ${entry.uid}, gid ${entry.gid}`
    : `uid ${entry.uid} (${owner}), gid ${entry.gid} (${group})`
  return { text, title }
}
