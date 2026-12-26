import { Bell } from "lucide-react"
import { useEffect, useRef, useState } from "react"
import type { Range } from "@/api/types"
import { Button } from "@/components/ui"
import { useShown } from "./live"
import { busy } from "./RangeState"

// A Range takes minutes to come up, and people read something else meanwhile, often in another tab.

const EVERY = 15_000 // a tab in the back has no event stream (live.ts), so it asks

/** Tells of the person's own Ranges that came up or failed: to a screen reader, and in a tab in the back by its title and,
 * when they allowed it, a notice of the browser. again reads the Ranges. */
export function Ready({ ranges, again }: { ranges?: Range[]; again: () => unknown }) {
  const shown = useShown()
  const was = useRef(new Map<number, string>())
  const [news, setNews] = useState({ says: "", title: "" })
  useEffect(() => {
    for (const r of ranges ?? []) {
      const before = was.current.get(r.id)
      was.current.set(r.id, r.state)
      if (!before || !busy(before) || (r.state !== "deployed" && r.state !== "failed")) continue
      const ok = r.state === "deployed"
      const says = `Your Range ${r.blueprint} ${ok ? "is ready" : "failed"}.`
      // The same words again are no change to a screen reader: a space at the end makes them one.
      setNews((n) => ({ says: n.says === says ? `${says}\u00a0` : says, title: `${ok ? "Ready" : "Failed"}: ${r.blueprint}` }))
      if (!shown) notice(ok ? "Your Range is ready" : "Your Range failed", r)
    }
  }, [ranges, shown])
  const waits = !shown && !!ranges?.some((r) => busy(r.state))
  const read = useRef(again)
  useEffect(() => { read.current = again })
  useEffect(() => {
    if (!waits) return
    const t = setInterval(() => read.current(), EVERY)
    return () => clearInterval(t)
  }, [waits])
  // The tab has its own name back once it is looked at.
  const title = shown ? "" : news.title
  useEffect(() => {
    if (!title) return
    const own = document.title
    document.title = `${title} - Guildhall`
    return () => { document.title = own }
  }, [title])
  useEffect(() => { if (shown) setNews((n) => n.title ? { ...n, title: "" } : n) }, [shown])
  return <p aria-live="polite" className="sr-only">{news.says}</p>
}

const allowed = () => ("Notification" in window ? Notification.permission : "denied")

function notice(title: string, r: Range) {
  if (allowed() !== "granted") return
  try {
    // Several tabs in the back tell of it once, as the tag is the same.
    const n = new Notification(title, { body: r.unitTitle ? `${r.blueprint}, for ${r.unitTitle}` : r.blueprint, tag: `range-${r.id}-${r.state}`, icon: "/favicon.svg" })
    n.onclick = () => { window.focus(); n.close() }
  } catch { /* browsers on phones have no such notice for a page: the title says it */ }
}

/** The way to be told, while a Range comes up. */
export function TellMe() {
  const [may, setMay] = useState(allowed)
  if (may === "default") {
    return <Button type="button" variant="normal" size="sm" onClick={() => { void Notification.requestPermission().then(setMay) }}><Bell aria-hidden /> Tell me when it is ready</Button>
  }
  return <p className="text-small text-muted">{may === "granted" ? "Your browser tells you when it is ready." : "The title of this tab says when it is ready."}</p>
}
