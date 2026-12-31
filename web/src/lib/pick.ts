/** Somebody to pick, with what a search finds them by. why says that they cannot be picked. staff are an Instructor, an Author
 * or an Admin. */
export type Pickable = { id: number; email: string; name: string; avatar: string; classes?: string[]; organizations?: string[]; staff?: boolean; why?: string }

/** Whether the letters of q are in s in their order and close together, so that "jweber" and "jonaz" find Jonas Weber. */
function loosely(s: string, q: string) {
  if (q.length < 3) return false
  let at = -1, first = -1
  for (const c of q) {
    at = s.indexOf(c, at + 1)
    if (at < 0) return typo(s, q)
    if (first < 0) first = at
  }
  return at - first < q.length * 2 || typo(s, q)
}

/** Whether a word of s begins like q but for one wrong, missing or extra letter. */
function typo(s: string, q: string) {
  if (q.length < 4) return false
  return s.split(/[\s@._-]+/).some((w) => [q.length - 1, q.length, q.length + 1].some((n) => {
    const a = w.slice(0, n)
    if (Math.abs(a.length - q.length) > 1) return false
    let i = 0, end = 0
    while (i < a.length && i < q.length && a[i] === q[i]) i++
    while (end < a.length - i && end < q.length - i && a[a.length - 1 - end] === q[q.length - 1 - end]) end++
    return Math.max(a.length, q.length) - i - end <= 1
  }))
}

/** How well a search finds a person, 0 the best: the whole name or email, the beginning of one or of a word in it, a part of
 * it, something like it. Undefined when it does not find them. */
export function rank(p: Pickable, search: string) {
  const q = search.trim().toLowerCase().replace(/\s+/g, " ")
  if (!q) return 0
  const texts = [p.name.toLowerCase(), p.email.toLowerCase()].filter(Boolean)
  if (texts.some((t) => t === q || t.split("@")[0] === q)) return 0
  if (texts.some((t) => t.startsWith(q))) return 1
  if (texts.some((t) => t.split(/[\s@._-]+/).some((w) => w.startsWith(q)))) return 2
  if (texts.some((t) => t.includes(q))) return 3
  return texts.some((t) => loosely(t, q)) ? 4 : undefined
}

/** The people a search and the two filters find, the best first and as they came where it finds them equally well. Each
 * person is there once, however many Classes or Organizations they are in. */
export function pick<P extends Pickable>(people: P[], { search = "", group = "", organization = "" }) {
  const seen = new Set<number>()
  return people
    .filter((p) => !seen.has(p.id) && seen.add(p.id) && (!group || p.classes?.includes(group)) && (!organization || p.organizations?.includes(organization)))
    .flatMap((p) => { const at = rank(p, search); return at === undefined ? [] : [{ p, at }] })
    .sort((a, b) => a.at - b.at).map((x) => x.p)
}

/** Whom "Select these" takes: no staff, who are chosen one by one, and nobody who cannot be. */
export const together = <P extends Pickable>(people: P[]) => people.filter((p) => !p.why && !p.staff)
