/**
 * A quiz's answers not saved yet, kept in this tab's session storage until they are saved, submitted or discarded, so
 * a refresh, Back, another page or a lost sign-in never drops them silently. A draft is kept for one person, Course
 * version and activity, over the saved copy it was picked from: once that copy changes (saved elsewhere, or newer work
 * in another tab), the draft is stale and goes, so it never replaces newer work.
 */
export type Draft = { base: Record<string, string>; picked: Record<string, string> }

type Store = Pick<Storage, "getItem" | "setItem" | "removeItem">
const session = (): Store | undefined => (typeof sessionStorage === "undefined" ? undefined : sessionStorage)

/** The key of one person's draft of one activity, in one Course version (or Preview). */
export const draftKey = (email: string, where: string, courseId: number, au: number) => `guildhall-draft:${email}:${where}:${courseId}:${au}`

/** Whether two sets of answers pick the same choice for every question. */
export function sameAnswers(a: Record<string, string>, b: Record<string, string>) {
  const keys = new Set([...Object.keys(a), ...Object.keys(b)])
  return [...keys].every((k) => (a[k] ?? "") === (b[k] ?? ""))
}

/** The draft to bring back over the saved answers, if one was picked from this same saved copy and differs from it. */
export function readDraft(key: string, saved: Record<string, string>, store = session()): Record<string, string> | undefined {
  if (!store) return undefined
  try {
    const d = JSON.parse(store.getItem(key) ?? "null") as Draft | null
    if (d && sameAnswers(d.base, saved) && !sameAnswers(d.picked, saved)) return d.picked
  } catch {
    // an unreadable draft is no draft
  }
  store.removeItem(key)
  return undefined
}

/** Keeps the answers picked over the saved copy, or forgets them once they are what is saved. */
export function keepDraft(key: string, saved: Record<string, string>, picked: Record<string, string>, store = session()) {
  if (!store) return
  if (sameAnswers(picked, saved)) store.removeItem(key)
  else store.setItem(key, JSON.stringify({ base: saved, picked } satisfies Draft))
}

/** Forgets a draft: submitted, or discarded on purpose. */
export function dropDraft(key: string, store = session()) {
  store?.removeItem(key)
}
