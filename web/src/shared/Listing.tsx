import type { UseQueryResult } from "@tanstack/react-query"
import { Fragment, type ReactNode, useEffect, useRef } from "react"
import type { Page } from "@/api/types"
import { Button, EmptyState, Loading, ReadError } from "@/components/ui"
import { SearchBox } from "./SearchBox"

/** How many rows of a long list the server sends at first, and how many each press of Show more adds. */
export const PAGE = 50
const SEARCH_FROM = 3 // a search box helps only once the list outgrows a glance

/** Whether a search finds one of the texts. */
export const found = (search: string, texts: (string | undefined)[]) => {
  const q = search.trim().toLowerCase()
  return !q || texts.some((t) => t?.toLowerCase().includes(q))
}

/** The line over a list: how many of it show, and its search box. found: how many the filter finds, where fewer of them
 * show. children: more filters, before them. after: what follows the box. */
export function FilterLine({ what, total, shown, found = shown, value, onChange, children, after }: {
  what: string; total: number; shown: number; found?: number; value: string; onChange: (s: string) => void; children?: ReactNode; after?: ReactNode
}) {
  const search = total > SEARCH_FROM || value !== ""
  if (!search && !children && !after) return null
  return (
    <div className="mb-4 flex flex-wrap items-center gap-2">
      {children}
      {search && <span role="status" className="text-small text-muted">Showing {shown} of {found > shown && found < total ? `${found} found` : total}</span>}
      <span className="flex-1" />
      {search && (
        <SearchBox label={`Search ${what}`} placeholder="Search" className="w-56 max-w-full min-w-0" value={value} onChange={onChange} />
      )}
      {after}
    </div>
  )
}

/** Shows more of the list before it. The focus goes to the first of what comes, so that nobody is left behind it.
 * busy: more is on its way from the server. */
export function ShowMore({ shown, total, step, busy, className = "mt-3", onMore }: { shown: number; total: number; step: number; busy?: boolean; className?: string; onMore: () => void }) {
  const asked = useRef<{ list: Element | null; from: number }>(undefined)
  useEffect(() => {
    const a = asked.current
    if (!a || shown <= a.from) return
    asked.current = undefined
    const rows = a.list?.querySelector("tbody") ?? a.list // a row may hold a list of its own
    rows?.children[a.from]?.querySelector<HTMLElement>("a, button")?.focus()
  }, [shown])
  if (total <= shown) return null
  return (
    <Button variant="normal" className={className} aria-disabled={busy} onClick={(e) => {
      if (busy) return
      asked.current = { list: e.currentTarget.previousElementSibling, from: shown }
      onMore()
    }}>Show {Math.min(step, total - shown)} more</Button>
  )
}

/** What a Listing is told of a list the server sends in pages (usePage). */
export const paged = (l: { data?: Page<unknown>; list: UseQueryResult<unknown>; search: string; setSearch: (s: string) => void; more: () => void }) => ({
  list: l.list, total: l.data?.total ?? 0, shown: l.data?.items.length ?? 0, found: l.data?.found, search: l.search, onSearch: l.setSearch, onMore: l.more,
})

/** A list read from the server: that it is on its way or failed, its filter line, and what shows when it is empty or the filter finds nothing.
 * none: what to say of the latter instead. */
export function Listing({ what, list, total, shown, found, search, onSearch, onMore, onClear, filters, after, empty, none, children }: {
  what: string; list: UseQueryResult<unknown>; total: number; shown: number; none?: ReactNode; found?: number; search: string; onSearch: (s: string) => void; onMore?: () => void
  onClear?: () => void; filters?: ReactNode; after?: ReactNode; empty: ReactNode; children: ReactNode
}) {
  return (
    <>
      {list.isError && <ReadError what={`The ${what}`} error={list.error} onRetry={() => list.refetch()} retrying={list.isFetching} stale={!!list.data} className="mb-4" />}
      {list.isPending && <Loading what={`the ${what}`} />}
      {total > 0 && <FilterLine what={what} total={total} shown={shown} found={found} value={search} onChange={onSearch} after={after}>{filters}</FilterLine>}
      {list.isSuccess && total === 0 && empty}
      {total > 0 && shown === 0 && (none || (
        <EmptyState small title={`No ${what} match this filter`}
          action={<Button variant="normal" size="sm" onClick={() => { onSearch(""); onClear?.() }}>Clear filter</Button>} />
      ))}
      {shown > 0 && children}
      {onMore && <ShowMore shown={shown} total={found ?? total} step={PAGE} busy={list.isFetching} onMore={onMore} />}
    </>
  )
}

/** A table in its panel, which on a phone shows a card for each row: every cell but the first is a Cell, with its own
 * label. head: a column's name, or none to show. */
/** nums: the names of the columns that hold a number, which stands in their middle (Cell num). */
export function Table({ label, head, nums = [], className = "", children }: { label: string; head: (ReactNode | null)[]; nums?: string[]; className?: string; children: ReactNode }) {
  return (
    <div className="panel min-w-0 p-0">
      <div className="relative overflow-x-auto px-2 py-1.5" tabIndex={0} role="region" aria-label={label}>
        <table className={`cards ${className}`}>
          <thead><tr>{head.map((h, i) => <th key={i} className={nums.includes(String(h)) ? "num" : undefined}>{h ?? <span className="sr-only">Actions</span>}</th>)}</tr></thead>
          <tbody>{children}</tbody>
        </table>
      </div>
    </div>
  )
}

/** A cell with nothing to say, which a phone leaves out. */
export const NoCell = ({ children }: { children?: ReactNode }) => <td className="text-muted max-sm:hidden">-{children}</td>

/** A cell under its column's name, which it says itself on a phone. */
export const Cell = ({ label, num, className = "", children }: { label: string; num?: boolean; className?: string; children: ReactNode }) => (
  <td className={`${num ? "num " : ""}${className}` || undefined}><span className="lbl">{label}</span><div className="min-w-0">{children}</div></td>
)

/** Words that may hold an email address, which goes on in the next line after its @ and not in the middle of a name. */
export const Mailed = ({ children }: { children: string }) => children.split(/(?<=@)/).map((x, i) => <Fragment key={i}>{i > 0 && <wbr />}{x}</Fragment>)
