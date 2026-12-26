// What clears the answers of lib/answers.ts at sign-in and sign-out. Every page can do that, so it is apart from the rest.

export const PREFIX = "guildhall-answers:", EXAM = PREFIX + "exam:"
/** Where the browser keeps nothing: for as long as the page is open. */
export const kept = new Map<string, string>()

/** Drops what is kept, but for this person's. */
export function dropAnswers(but?: string) {
  kept.clear()
  const theirs = (k: string) => !!but && (k.startsWith(PREFIX + but + ":") || k.startsWith(EXAM + but + ":"))
  for (const s of [() => localStorage, () => sessionStorage]) {
    try { const at = s(); Object.keys(at).filter((k) => k.startsWith(PREFIX) && !theirs(k)).forEach((k) => at.removeItem(k)) } catch { /* nothing is kept */ }
  }
}
