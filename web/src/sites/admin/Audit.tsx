import { keepPreviousData, useQuery } from "@tanstack/react-query"
import { ArrowLeft, ArrowRight } from "lucide-react"
import { type FormEvent, useRef } from "react"
import { Link, useSearchParams } from "react-router"
import { api } from "@/api/client"
import type { AuditEvent, AuditPage, Class } from "@/api/types"
import { Badge, Button, EmptyState, Input, Loading, PageHeader, ReadError } from "@/components/ui"
import { doneTo, GROUPS, reasonOf, whatHappened } from "@/lib/audit"
import { minute, until } from "@/lib/format"
import { Cell, NoCell, Table } from "@/shared/Listing"

const PAGE = 50

/** The first moment of a day, YYYY-MM-DD, here where the browser is, or of the day after it. */
const midnight = (day: string, after = 0) => { const [y, m, d] = day.split("-").map(Number); return new Date(y, m - 1, d + after).toISOString() }

/** What people did to this install, the newest first, a page at a time. The address holds the filter, so that a link can lead to it. */
export function Audit() {
  const [params, setParams] = useSearchParams()
  const at = (name: string) => params.get(name) ?? ""
  const [by, action, from, to, before] = ["by", "action", "from", "to", "before"].map(at)
  const q = new URLSearchParams({ limit: String(PAGE) })
  const target = at("target")
  const simulation = at("simulation")
  const job = /^range:([1-9]\d*)$/.exec(target)?.[1]
  if (target) q.set("target", target)
  if (by) q.set("principal", by)
  if (action) q.set("action", `${action}.`)
  if (/^\d{4}-\d\d-\d\d$/.test(from)) q.set("since", midnight(from))
  if (/^\d{4}-\d\d-\d\d$/.test(to)) q.set("until", midnight(to, 1))
  if (before) q.set("before", before)
  const page = useQuery({ queryKey: ["audit", q.toString()], queryFn: () => api<AuditPage>(`/api/audit?${q}`), placeholderData: keepPreviousData })
  // An event names a Class by its number.
  const classes = useQuery({ queryKey: ["classes"], queryFn: () => api<Class[]>("/api/classes") }).data
  const top = useRef<HTMLDivElement>(null)
  const filtered = !!(by || action || from || to || target)
  const filter = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault()
    const f = new FormData(e.currentTarget)
    setParams(Object.fromEntries([...f].map(([k, v]) => [k, String(v).trim()]).filter(([, v]) => v)))
  }
  const older = () => {
    setParams((p) => { p.set("before", String(page.data!.next)); return p })
    top.current?.focus()
  }
  const d = page.data
  return (
    <>
      <PageHeader title="Audit" />
      {job && /^[1-9]\d*$/.test(simulation) && <Link className="mb-4 inline-block underline" to={`/teach/simulations?id=${simulation}&cleanup=${job}`}>Return to cleanup job</Link>}
      <form key={[by, action, from, to].join()} className="mb-4 flex flex-wrap items-end gap-3" aria-label="Filter the audit" onSubmit={filter}>
        {target && <><input type="hidden" name="target" value={target} /><input type="hidden" name="simulation" value={simulation} />
          <p className="min-w-0 self-center [overflow-wrap:anywhere]">Target · {target}</p></>}
        <div className="min-w-[min(100%,14rem)] flex-1"><label htmlFor="audit-by" className="slot-label">Done by</label>
          <Input id="audit-by" name="by" type="text" inputMode="email" autoComplete="off" defaultValue={by} placeholder="An email, in full" /></div>
        <div className="min-w-[min(100%,12rem)] flex-1"><label htmlFor="audit-action" className="slot-label">What</label>
          <select id="audit-action" name="action" defaultValue={action} className="input">
            <option value="">Everything</option>
            {GROUPS.map(([p, , all]) => <option key={p} value={p}>{all}</option>)}
          </select></div>
        <div><label htmlFor="audit-from" className="slot-label">From</label><Input id="audit-from" name="from" type="date" defaultValue={from} /></div>
        <div><label htmlFor="audit-to" className="slot-label">To</label><Input id="audit-to" name="to" type="date" defaultValue={to} /></div>
        <Button type="submit" variant="normal">Filter</Button>
        {filtered && <Button type="button" variant="plain" onClick={() => setParams({})}>Clear</Button>}
      </form>
      {page.isError && <ReadError what="The audit" error={page.error} onRetry={() => page.refetch()} retrying={page.isFetching} stale={!!d} className="mb-4" />}
      {page.isPending && <Loading what="the audit" />}
      <div ref={top} tabIndex={-1} className="outline-none" aria-busy={page.isFetching}>
        {d && (d.events.length === 0
          ? <EmptyState small title={filtered ? "No event matches this filter" : "No event yet"} />
          : (
            <Table label="Events" head={["When", "Who", "What", "To what"]}>
              {d.events.map((e) => <Row key={e.id} e={e} classes={classes} />)}
            </Table>
          ))}
      </div>
      {d && (
        <div className="mt-3 flex flex-wrap items-center gap-3">
          {before && <Button variant="normal" onClick={() => { setParams((p) => { p.delete("before"); return p }); top.current?.focus() }}><ArrowLeft aria-hidden /> Newest</Button>}
          {d.next > 0 && <Button variant="normal" disabled={page.isPlaceholderData} onClick={older}>Older <ArrowRight aria-hidden /></Button>}
          {d.oldest && <p className="text-small text-muted">It goes back to {until(d.oldest)}. {d.next === 0 && !filtered && "This is the last page."}</p>}
        </div>
      )}
    </>
  )
}

/** A time in words, with its year once that is another one. */
const when = (t: string) => (new Date(t).getFullYear() === new Date().getFullYear() ? minute(t) : until(t))

function Row({ e, classes }: { e: AuditEvent; classes?: Class[] }) {
  const to = doneTo(e.target)
  const why = reasonOf(e.reason ?? "", classes)
  return (
    <tr>
      <td className="whitespace-nowrap"><time dateTime={e.at}>{when(e.at)}</time></td>
      <Cell label="Who"><span className="[overflow-wrap:anywhere]">{e.principal || "Nobody signed in"}</span></Cell>
      <Cell label="What">
        {whatHappened(e)}{e.outcome !== "ok" && <> <Badge tone={e.outcome === "denied" ? "warn" : "bad"}>{e.outcome === "denied" ? "Refused" : "Failed"}</Badge></>}
        {(e.times ?? 0) > 1 && <span className="block text-small text-muted">{e.times} times, last {when(e.last!)}</span>}
      </Cell>
      {to || why
        ? <Cell label="To what"><span className="[overflow-wrap:anywhere]">{to}</span>{why && <span className="block text-small text-muted [overflow-wrap:anywhere]">{why}</span>}</Cell>
        : <NoCell />}
    </tr>
  )
}
