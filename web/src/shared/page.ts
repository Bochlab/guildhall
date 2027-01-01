import { useEffect, useState } from "react"
import type { Page } from "@/api/types"
import { PAGE } from "./Listing"
import { useLive } from "./live"
import { useKept } from "./place"

const PAUSE = 250 // a word is typed before it is searched for

/** A long list as the server sends it: the first of what its search and its filter find. key: the list's own, which
 * whatever changes it refreshes. only: the filter. of: where in the answer the page is, when it holds more. */
export function usePage<T, A = Page<T>>(key: string | string[], path: string, { only = "", more = "", of = (a: A) => a as unknown as Page<T> } = {}) {
  const [search, setSearch] = useKept("search", "")
  const [limit, setLimit] = useKept("max", PAGE)
  const [asked, ask] = useState(search)
  // Another search begins at the top again, in one read.
  useEffect(() => {
    if (search === asked) return
    const t = setTimeout(() => { ask(search); setLimit(PAGE) }, search ? PAUSE : 0)
    return () => clearTimeout(t)
  }, [search, asked, setLimit])
  const q = `${new URLSearchParams({ ...(asked.trim() && { search: asked.trim() }), ...(only && { only }), limit: String(limit) })}${more}`
  const list = useLive<A>([key, "page", q].flat(), `${path}?${q}`, { keep: true })
  return {
    list, data: list.data && of(list.data), search, setSearch,
    /** Begins at the top again, for another filter. */
    top: () => setLimit(PAGE),
    more: () => setLimit(limit + PAGE),
  }
}
