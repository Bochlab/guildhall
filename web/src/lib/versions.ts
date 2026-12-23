/** One entry for one thing, a Blueprint or Course slug or a Dependency kind and name, out of every version of it the
 * API lists: lists show entries, never versions side by side. */
export type Entry<T> = {
  key: string
  /** The version that matters: the Approved one, else the newest Candidate, else the newest of the rest. */
  shown: T
  /** A Candidate newer than the shown Approved version, waiting for review. */
  newer?: T
  /** Every version, newest first, the shown one included: the entry's history. */
  versions: T[]
}

type Version = { id: number; status: string }

/** Groups versions by key into entries, in the order their keys first appear. Newer means a higher id; of several
 * Approved versions (a Dependency's), the newest is shown. */
export function oneEach<T extends Version>(rows: T[], key: (r: T) => string): Entry<T>[] {
  const groups = new Map<string, T[]>()
  for (const r of rows) groups.set(key(r), [...(groups.get(key(r)) ?? []), r])
  return [...groups].map(([k, rs]) => {
    const versions = [...rs].sort((a, b) => b.id - a.id)
    const candidate = versions.find((v) => v.status === "candidate")
    const shown = versions.find((v) => v.status === "approved") ?? candidate ?? versions[0]
    const newer = shown.status === "approved" && candidate && candidate.id > shown.id ? candidate : undefined
    return { key: k, shown, newer, versions }
  })
}

/** Blueprint versions, as a Dependency's usedBy, as one label per Blueprint slug (a rename keeps it, two Blueprints
 * of one name stay two): its latest name, then each version once, in the order the slugs first appear. */
export function bySlug(refs: { id: number; slug: string; name: string; version: string }[]) {
  const slugs = new Map<string, typeof refs>()
  for (const r of refs) slugs.set(r.slug, [...(slugs.get(r.slug) ?? []), r])
  return [...slugs.values()].map((rs) => {
    const latest = rs.reduce((a, b) => (b.id > a.id ? b : a))
    const versions = [...new Set([...rs].sort((a, b) => a.id - b.id).map((r) => `v${r.version}`))]
    return `${latest.name} ${versions.join(", ")}`
  })
}

/** Whether a status filter takes the entry: by its shown version's status, and as a Candidate while any of its
 * versions waits for review, newer or older than the shown one (a Dependency's older revision can). */
export const hasStatus = (e: Entry<Version>, status: string) =>
  status === "all" || e.shown.status === status || (status === "candidate" && e.versions.some((v) => v.status === "candidate"))
