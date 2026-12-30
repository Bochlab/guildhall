import { useEffect, useState, type MouseEvent } from "react"
import { useLocation, useNavigate, useNavigationType } from "react-router"

// Where a person was in a list, for when they come back to it: what they had narrowed it to, how much of it showed and
// which row they opened. It belongs to one entry of the browser's history, so a fresh visit begins with the whole list.
// It is in the page's memory alone, never in an address, and goes with the login as everything read does (App.tsx).
const kept = new Map<string, unknown>()

/** The entry's name here. Its path is in it, as the tab's first entry and each # link of a lesson have one key. */
const useEntry = () => { const { key, pathname } = useLocation(); return key + pathname }

/** A state of a list that is as it was when the person comes back. name: which one of the page's. */
export function useKept<T>(name: string, first: T) {
  const at = `${useEntry()} ${name}`
  const [value, set] = useState(() => (kept.has(at) ? (kept.get(at) as T) : first))
  useEffect(() => { kept.set(at, value) }, [at, value])
  return [value, set] as const
}

/** A deep link should leave focus to Back when a row was opened from this entry. */
export function useReturningToRow() {
  const entry = useEntry()
  return useNavigationType() === "POP" && kept.has(`${entry} opened`)
}

/** Notes which link of the page was opened, and gives the one opened from this entry before. */
export function useOpened() {
  const at = `${useEntry()} opened`
  useEffect(() => {
    const note = (e: Event) => {
      const link = (e.target as Element).closest?.("main a[href]")
      if (link && !link.closest("nav")) kept.set(at, {
        href: link.getAttribute("href"), section: link.closest("[data-return-scope]")?.id,
      })
    }
    document.addEventListener("click", note, true)
    return () => document.removeEventListener("click", note, true)
  }, [at])
  return () => {
    const opened = kept.get(at) as { href: string; section?: string } | undefined
    if (!opened) return
    const root = opened.section ? document.getElementById(opened.section) : document.querySelector("main")
    return root && [...root.querySelectorAll<HTMLElement>("a[href]")].find(a => a.getAttribute("href") === opened.href)
  }
}

/** The entry the person is at. It outlives a frame, as each site has its own. */
let here: { key: string; path: string; idx?: number } | undefined

/** Follows a link up to the page the person came from as Back does, so that they find it as they left it. */
export function useReturn() {
  const { key, pathname, search } = useLocation()
  const how = useNavigationType()
  const navigate = useNavigate()
  useEffect(() => {
    const idx: number | undefined = window.history.state?.idx // React Router's count, which an entry of a # link lacks
    if (here && here.key !== key && how !== "POP") {
      // A page left while it still loaded is an entry never shown here: Back would lead to it.
      const next = idx === undefined || here.idx === undefined || idx === here.idx + 1
      kept.set(`${key} from`, how === "REPLACE" ? kept.get(`${here.key} from`) : next ? here.path : undefined)
    }
    here = { key, path: pathname + search, idx }
  }, [key, pathname, search, how])
  return (e: MouseEvent, to: string) => {
    if (e.ctrlKey || e.metaKey || e.shiftKey || e.altKey || kept.get(`${key} from`) !== to) return
    e.preventDefault()
    navigate(-1)
  }
}
