import { useCallback, useEffect, useSyncExternalStore } from "react"
import { EXAM, kept, PREFIX } from "./dropAnswers"

// What a learner typed for the Checks of a Range Unit and did not hand in yet: the same on its page and beside the machine's
// screen, which are two tabs, and there again after a reload. It is one person's and one Range's: what is right on one
// Range may be wrong on the next. It goes when the person signs out or someone else signs in (lib/unsaved.ts). What
// belongs to an Exam never outlives its tabs, so that nobody finds it later in this browser.

type Answers = Record<string, string>
const none = "{}"
const heard = new Set<() => void>()

const store = (key: string) => (key.startsWith(EXAM) ? sessionStorage : localStorage)
const one = (key: string) => { try { return store(key).getItem(key) ?? kept.get(key) } catch { return kept.get(key) } }
// Range 0 is none yet: what was typed while it was on its way is for the Range that comes.
const unborn = (key: string) => key.replace(/\d+$/, "0")
const read = (key: string) => one(key) ?? one(unborn(key)) ?? none
const tell = () => heard.forEach((f) => f())

// A tab's own store tells no other tab, so an Exam's answers are said aloud to the tabs that are open now.
type Said = { all: string; key: string; now: string }
let tabs: BroadcastChannel | undefined
const listen = (f: () => void) => {
  heard.add(f)
  if (!tabs && typeof BroadcastChannel !== "undefined") {
    tabs = new BroadcastChannel("guildhall-exam")
    tabs.onmessage = ({ data: { all, key, now } }: MessageEvent<Said>) => { write(all, key, now); tell() }
  }
  addEventListener("storage", f)
  return () => {
    heard.delete(f)
    removeEventListener("storage", f)
    if (!heard.size) { tabs?.close(); tabs = undefined }
  }
}

export const answersOf = (email: string, unit: string, exam = false) => `${exam ? EXAM : PREFIX}${email}:${unit}/`
export const readAnswers = (key: string) => JSON.parse(read(key)) as Answers
function write(all: string, key: string, now: string) {
  try {
    const s = store(key)
    Object.keys(s).filter((k) => k.startsWith(all) && k !== key).forEach((k) => s.removeItem(k))
    s.setItem(key, now)
  } catch { kept.set(key, now) }
}
/** Keeps an answer for the Range that key names, and drops those for the unit's (all) Ranges before it. */
export function keepAnswer(all: string, key: string, check: string, value: string) {
  const now = JSON.stringify({ ...readAnswers(key), [check]: value })
  write(all, key, now)
  if (key.startsWith(EXAM)) tabs?.postMessage({ all, key, now } satisfies Said)
  tell()
}
/** Gives what was typed before the Range was there to that Range, so that no later one gets it. */
export function giveAnswers(all: string, key: string) {
  const early = unborn(key), now = key === early ? undefined : one(early)
  if (now === undefined) return
  write(all, key, one(key) ?? now)
  kept.delete(early)
}

/** The answers for one unit (its version, sitting and key) on one Range of a person. */
export function useAnswers(email: string, unit: string, range: number, exam: boolean) {
  const all = answersOf(email, unit, exam), key = all + range
  const text = useSyncExternalStore(listen, () => read(key), () => none)
  useEffect(() => giveAnswers(all, key), [all, key])
  const answer = useCallback((check: string, value: string) => keepAnswer(all, key, check, value), [all, key])
  return [JSON.parse(text) as Answers, answer] as const
}
