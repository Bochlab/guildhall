import type { UseQueryResult } from "@tanstack/react-query"
import { Search } from "lucide-react"
import type { ReactNode } from "react"
import { flushSync } from "react-dom"
import { Button, EmptyState, Input, Loading, ReadError } from "@/components/ui"

const SEARCH_FROM = 3 // a search box helps only once the list outgrows a glance

/** Whether a search finds one of the texts. */
export const found = (search: string, texts: (string | undefined)[]) => {
  const q = search.trim().toLowerCase()
  return !q || texts.some((t) => t?.toLowerCase().includes(q))
}

/** The line over a list: how many of it show, and its search box. children: more filters, before them. after: what follows the box. */
export function FilterLine({ what, total, shown, value, onChange, children, after }: {
  what: string; total: number; shown: number; value: string; onChange: (s: string) => void; children?: ReactNode; after?: ReactNode
}) {
  const search = total > SEARCH_FROM || value !== ""
  if (!search && !children && !after) return null
  return (
    <div className="mb-4 flex flex-wrap items-center gap-2">
      {children}
      {search && <span role="status" className="text-small text-muted">Showing {shown} of {total}</span>}
      <span className="flex-1" />
      {search && (
        <div className="relative max-w-full min-w-0">
          <Search className="pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-muted" aria-hidden />
          <Input type="search" aria-label={`Search ${what}`} placeholder="Search" className="w-56 max-w-full pl-8" value={value} onChange={(e) => onChange(e.target.value)} />
        </div>
      )}
      {after}
    </div>
  )
}

/** Shows more of the list before it. The focus goes to the first of what came, so that nobody is left behind it. */
export function ShowMore({ shown, total, step, onMore }: { shown: number; total: number; step: number; onMore: () => void }) {
  if (total <= shown) return null
  return (
    <Button variant="normal" className="mt-3" onClick={(e) => {
      const list = e.currentTarget.previousElementSibling
      flushSync(onMore)
      list?.querySelectorAll("tbody tr, li")[shown]?.querySelector("a")?.focus()
    }}>Show {Math.min(step, total - shown)} more</Button>
  )
}

/** A list read from the server: that it is on its way or failed, its filter line, and what shows when it is empty or the filter finds nothing. */
export function Listing({ what, list, total, shown, search, onSearch, onClear, filters, after, empty, children }: {
  what: string; list: UseQueryResult<unknown>; total: number; shown: number; search: string; onSearch: (s: string) => void
  onClear?: () => void; filters?: ReactNode; after?: ReactNode; empty: ReactNode; children: ReactNode
}) {
  return (
    <>
      {list.isError && <ReadError what={`The ${what}`} error={list.error} onRetry={() => list.refetch()} retrying={list.isFetching} stale={!!list.data} className="mb-4" />}
      {list.isPending && <Loading what={`the ${what}`} />}
      {total > 0 && <FilterLine what={what} total={total} shown={shown} value={search} onChange={onSearch} after={after}>{filters}</FilterLine>}
      {list.isSuccess && total === 0 && empty}
      {total > 0 && shown === 0 && (
        <EmptyState small title={`No ${what} match this filter`}
          action={<Button variant="normal" size="sm" onClick={() => { onSearch(""); onClear?.() }}>Clear filter</Button>} />
      )}
      {shown > 0 && children}
    </>
  )
}

/** A table in its panel, which on a phone shows a card for each row: every cell but the first is a Cell, with its own
 * label. head: a column's name, or none to show. */
export function Table({ label, head, className = "", children }: { label: string; head: (ReactNode | null)[]; className?: string; children: ReactNode }) {
  return (
    <div className="panel min-w-0 p-0">
      <div className="relative overflow-x-auto px-2 py-1.5" tabIndex={0} role="region" aria-label={label}>
        <table className={`cards ${className}`}>
          <thead><tr>{head.map((h, i) => <th key={i}>{h ?? <span className="sr-only">Actions</span>}</th>)}</tr></thead>
          <tbody>{children}</tbody>
        </table>
      </div>
    </div>
  )
}

/** A cell with nothing to say, which a phone leaves out. */
export const NoCell = ({ children }: { children?: ReactNode }) => <td className="text-muted max-sm:hidden">-{children}</td>

/** A cell under its column's name, which it says itself on a phone. */
export const Cell = ({ label, className, title, children }: { label: string; className?: string; title?: string; children: ReactNode }) => (
  <td className={className} title={title}><span className="lbl">{label}</span><div className="min-w-0">{children}</div></td>
)
