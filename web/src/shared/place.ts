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

/** Notes which link of the page was opened, and gives the one opened from this entry before. */
export function useOpened() {
  const at = `${useEntry()} opened`
  useEffect(() => {
    const note = (e: Event) => {
      const link = (e.target as Element).closest?.("main a[href]")
      if (link && !link.closest("nav")) kept.set(at, link.getAttribute("href"))
    }
    document.addEventListener("click", note, true)
    return () => document.removeEventListener("click", note, true)
  }, [at])
  return () => {
    const href = kept.get(at)
    return href !== undefined && [...document.querySelectorAll<HTMLElement>("main a[href]")].find((a) => a.getAttribute("href") === href)
  }
}

/** The entry the person is at. It outlives a frame, as each site has its own. */
let here: { key: string; path: string } | undefined

/** Follows a link up to the page the person came from as Back does, so that they find it as they left it. */
export function useReturn() {
  const { key, pathname, search } = useLocation()
  const how = useNavigationType()
  const navigate = useNavigate()
  useEffect(() => {
    if (here && here.key !== key && how !== "POP") kept.set(`${key} from`, how === "PUSH" ? here.path : kept.get(`${here.key} from`))
    here = { key, path: pathname + search }
  }, [key, pathname, search, how])
  return (e: MouseEvent, to: string) => {
    if (e.ctrlKey || e.metaKey || e.shiftKey || e.altKey || kept.get(`${key} from`) !== to) return
    e.preventDefault()
    navigate(-1)
  }
}
