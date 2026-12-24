import { useEffect, useState, type MouseEvent } from "react"
import { useLocation, useNavigate } from "react-router"

// Where a person was in a list, for when they come back to it: what they had narrowed it to, how much of it showed and
// which row they opened. It belongs to one entry of the browser's history, so a fresh visit begins with the whole list.
// It is in the page's memory alone, never in an address, and goes with the login as everything read does (App.tsx).
const kept = new Map<string, unknown>()

/** A state of a list that is as it was when the person comes back. name: which one of the page's. */
export function useKept<T>(name: string, first: T) {
  const at = `${useLocation().key} ${name}`
  const [value, set] = useState(() => (kept.has(at) ? (kept.get(at) as T) : first))
  useEffect(() => { kept.set(at, value) }, [at, value])
  return [value, set] as const
}

/** Notes which link of the page was opened, and gives the one opened from this entry before. */
export function useOpened() {
  const at = `${useLocation().key} opened`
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

/** Follows a link up to the page the person came from as Back does, so that they find it as they left it. */
export function useReturn() {
  const { pathname, search } = useLocation()
  const navigate = useNavigate()
  const entry = () => (window.history.state as { idx?: number } | null)?.idx ?? 0
  useEffect(() => { kept.set(`path ${entry()}`, pathname + search) }, [pathname, search])
  return (e: MouseEvent, to: string) => {
    if (e.ctrlKey || e.metaKey || e.shiftKey || e.altKey || kept.get(`path ${entry() - 1}`) !== to) return
    e.preventDefault()
    navigate(-1)
  }
}
