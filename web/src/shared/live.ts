import { keepPreviousData, type QueryClient, type QueryKey, useQuery, useQueryClient } from "@tanstack/react-query"
import { useEffect, useRef, useSyncExternalStore } from "react"
import { FRESH, tagged } from "@/api/client"
import { Tags } from "@/lib/live"

// One event stream per page tells when an answer it shows is another one. Only a page that is shown has one: over plain
// HTTP a browser has six connections for all its tabs, and streams of hidden ones would leave none.

const RETRY = 60_000
const SILENT = 10_000 // the server speaks at once, so a stream that says nothing for so long is held back on its way

const followed = new Map<string, { key: QueryKey; n: number }>()
const tags = new Tags()
let qc: QueryClient
let stream: EventSource | undefined
let open = "" // what the stream follows
let told = false // the stream speaks: what is followed is as the page shows it, until the stream says otherwise
let retry: number | undefined
let silent: number | undefined
let soon: number | undefined
const due = new Map<string, number>() // reads to come, by path

const again = (path: string) => { const f = followed.get(path); if (f) void qc.invalidateQueries({ queryKey: f.key, exact: true }) }

function follow() {
  const want = document.visibilityState === "hidden" ? "" : [...followed.keys()].sort().map((p) => `on=${encodeURIComponent(p)}`).join("&")
  if (want === open) return
  stream?.close()
  clearTimeout(retry)
  clearTimeout(silent)
  open = want
  told = false
  if (!want) return
  const es = stream = new EventSource(`/api/events?${want}`)
  // No stream to be had: read now and then instead, and ask for it again.
  const without = () => {
    es.close()
    clearTimeout(silent)
    told = false
    retry = window.setTimeout(() => { followed.forEach((_, path) => again(path)); open = ""; follow() }, RETRY)
  }
  silent = window.setTimeout(without, SILENT)
  es.onmessage = (e) => {
    clearTimeout(silent)
    told = true
    const { path, tag } = JSON.parse(e.data) as { path: string; tag: string }
    if (tags.told(path, tag)) again(path)
  }
  // Refused, such as one stream too many, the browser gives up; cut off, it asks again by itself.
  es.onerror = () => {
    if (es !== stream) return
    told = false
    if (es.readyState === EventSource.CLOSED) without()
  }
}

// A page that opens drops what the last one followed and adds its own: one new stream for all of it.
const later = () => { clearTimeout(soon); soon = window.setTimeout(follow, 50) }
if (typeof document !== "undefined") document.addEventListener("visibilitychange", follow)

/** A GET that is read again whenever its answer changes on the server, which must list it (watched in events.go).
 * keep: while another path of it is read, what the last one answered stays. */
export function useLive<T>(key: QueryKey, path: string, { enabled = true, keep = false } = {}) {
  const client = useQueryClient()
  const name = JSON.stringify(key)
  useEffect(() => {
    if (!enabled) return
    qc = client
    const f = followed.get(path) ?? { key: JSON.parse(name) as QueryKey, n: 0 }
    f.n++
    followed.set(path, f)
    later()
    return () => { if (--f.n === 0) followed.delete(path); later() }
  }, [client, name, path, enabled])
  return useQuery({
    queryKey: key, enabled, staleTime: () => (told ? Infinity : FRESH), placeholderData: keep ? keepPreviousData : undefined,
    queryFn: () => {
      clearTimeout(due.get(path))
      return tags.read(path, () => tagged<T>(path), (after) => due.set(path, window.setTimeout(again, after, path)))
    },
  })
}

/** Calls then when data is another than before, not for the first. */
export function useNews(data: unknown, then: () => void) {
  const last = useRef(data)
  useEffect(() => {
    if (last.current !== undefined && last.current !== data) then()
    last.current = data
  })
}

const seen = (f: () => void) => { document.addEventListener("visibilitychange", f); return () => document.removeEventListener("visibilitychange", f) }

/** Whether this page is shown, not in a tab behind others. */
export const useShown = () => useSyncExternalStore(seen, () => document.visibilityState !== "hidden", () => true)
