import { keepPreviousData, useQuery } from "@tanstack/react-query"
import { ArrowLeft, ArrowRight, ChevronDown, ChevronRight, X } from "lucide-react"
import { Fragment, type ReactNode, useEffect, useRef, useState } from "react"
import { Link, useSearchParams } from "react-router"
import { api } from "@/api/client"
import type { AuditCount, AuditEvent, AuditOverview, AuditPage } from "@/api/types"
import { Badge, Button, EmptyState, Input, Loading, PageHeader, ReadError, ReadState } from "@/components/ui"
import { minute, until } from "@/lib/format"
import { Cell, Mailed, NoCell, Table } from "@/shared/Listing"
import { SearchBox } from "@/shared/SearchBox"
import { TimeChart, TimeLegend } from "@/shared/TimeChart"

const PAGE = 50
const FILTERS = ["q", "outcome", "action", "by", "from", "to", "target"]
const SPANS: [string, number][] = [["Last hour", 1], ["Day", 24], ["Week", 7 * 24], ["30 days", 30 * 24]]

/** A time of the address: a whole one, or a day, YYYY-MM-DD, here where the browser is, or the day after it. */
function moment(text: string, after = 0) {
  if (/^\d{4}-\d\d-\d\d$/.test(text)) { const [y, m, d] = text.split("-").map(Number); return new Date(y, m - 1, d + after).toISOString() }
  const t = new Date(text)
  return text && !Number.isNaN(+t) ? t.toISOString().replace(/\.\d+/, "") : ""
}
/** The same as an input for date and time holds it. */
const field = (iso: string) => (iso ? new Date(iso).toLocaleString("sv-SE").slice(0, 16).replace(" ", "T") : "")

/** What people did to this install: one search, its shape over time, and its events, the newest first. The address holds
 * the search, so that a link leads to it. */
export function Audit() {
  const [params, setParams] = useSearchParams()
  const at = (name: string) => params.get(name) ?? ""
  const [text, outcome, action, by, target, before, simulation] = ["q", "outcome", "action", "by", "target", "before", "simulation"].map(at)
  const since = moment(at("from")), end = moment(at("to"), 1)
  const q = new URLSearchParams()
  for (const [k, v] of Object.entries({ q: text, outcome, action: action && `${action}.`, principal: by, target, since, until: end })) if (v) q.set(k, v)
  const pages = new URLSearchParams([["limit", String(PAGE)], ...q, ...(before ? [["before", before]] : [])])
  const job = /^range:([1-9]\d*)$/.exec(target)?.[1]
  const page = useQuery({ queryKey: ["audit", pages.toString()], queryFn: () => api<AuditPage>(`/api/audit?${pages}`), placeholderData: keepPreviousData })
  const sums = useQuery({ queryKey: ["audit-overview", q.toString()], queryFn: () => api<AuditOverview>(`/api/audit/overview?${new URLSearchParams([...q, ["zone", String(-new Date().getTimezoneOffset())]])}`), placeholderData: keepPreviousData })
  const top = useRef<HTMLDivElement>(null)
  const [typed, setTyped] = useState(text)
  const [seen, setSeen] = useState(text)
  if (seen !== text) { setSeen(text); if (typed.trim() !== text) setTyped(text) } // the address changed by itself
  /** Changes the filter, which begins at its newest event again. */
  const set = (to: Record<string, string>, replace = false) => setParams((p) => {
    p.delete("before")
    for (const [k, v] of Object.entries(to)) if (v) p.set(k, v); else p.delete(k)
    return p
  }, { replace })
  useEffect(() => {
    if (typed.trim() === text) return
    const wait = setTimeout(() => set({ q: typed.trim() }, true), 300)
    return () => clearTimeout(wait)
  })
  const filtered = FILTERS.some((k) => at(k))
  const clear = () => { setTyped(""); setParams({}) }
  const d = page.data, o = sums.data
  const turn = (to: string) => { setParams((p) => { if (to) p.set("before", to); else p.delete("before"); return p }); top.current?.focus() }
  return (
    <>
      <PageHeader title="Audit" line="What people did here, and what was refused. Search by a name, a thing or a word, and a typing mistake is fine." />
      {job && /^[1-9]\d*$/.test(simulation) && <Link className="mb-4 inline-block underline" to={`/teach/simulations?id=${simulation}&cleanup=${job}`}>Return to cleanup job</Link>}
      <div className="mb-3 flex flex-wrap items-center gap-2">
        <SearchBox label="Search the audit" placeholder="Such as: sam certified, or refused settings" className="min-w-[min(100%,20rem)] flex-1" value={typed} onChange={setTyped} />
        {target && <button type="button" className="chip" aria-label={`Any target, not only ${target}`} onClick={() => set({ target: "", simulation: "" })}><span className="[overflow-wrap:anywhere]">Target · {target}</span><X aria-hidden className="size-4" /></button>}
        {filtered && <Button variant="plain" onClick={clear}>Clear</Button>}
      </div>
      {o?.meant.map((m) => <p key={m.word} className="mb-2 text-small text-muted" role="status">Nothing says “{m.word}”. It was taken for <b className="text-ink">{m.as.join(", ")}</b>.</p>)}
      <ReadState query={sums} what="the chart" />
      {o && (
        <section className="panel mb-5" aria-label="Over time" aria-busy={sums.isFetching}>
          <div className="mb-3 flex flex-wrap items-center gap-x-4 gap-y-2"><b role="status">{o.total.toLocaleString("en")} {o.total === 1 ? "event" : "events"}</b><TimeLegend /></div>
          <TimeChart label="Events over time" bars={o.bars} step={o.step} onPick={(from, to) => set({ from, to })} />
          <div className="mt-3 flex flex-wrap items-end gap-x-4 gap-y-2">
            <div role="group" aria-label="How far back" className="flex flex-wrap gap-1.5">
              {SPANS.map(([name, hours]) => <button key={name} type="button" className="chip" onClick={() => set({ from: new Date(Date.now() - hours * 3600_000).toISOString(), to: "" })}>{name}</button>)}
              <button type="button" className="chip" aria-pressed={!since && !end} onClick={() => set({ from: "", to: "" })}>All of it</button>
            </div>
            {([["From", "from", since], ["To", "to", end]] as const).map(([name, key, value]) => (
              <div key={key} className="flex items-center gap-2"><label htmlFor={`audit-${key}`} className="slot-label">{name}</label>
                <Input key={value} id={`audit-${key}`} type="datetime-local" className="w-auto" defaultValue={field(value)} onBlur={(e) => { if (e.target.value !== field(value)) set({ [key]: e.target.value && new Date(e.target.value).toISOString() }) }} onKeyDown={(e) => { if (e.key === "Enter") e.currentTarget.blur() }} /></div>
            ))}
          </div>
        </section>
      )}
      <div className="grid items-start gap-5 lg:grid-cols-[15rem_minmax(0,1fr)] lg:[&>:only-child]:col-span-2">
        {o && o.kinds.length + o.outcomes.length + o.people.length > 0 ? (
          <div className="panel grid gap-5 sm:max-lg:grid-cols-3">
            <Facet title="Result" all={o.outcomes} picked={outcome} onPick={(k) => set({ outcome: k })} />
            <Facet title="Kind" all={o.kinds} picked={action && `${action}.`} onPick={(k) => set({ action: k.replace(/\.$/, "") })} />
            <Facet title="Who" all={o.people} picked={by} onPick={(k) => set({ by: k })}>{o.otherPeople > 0 && <p className="mt-1.5 text-small text-muted">And {o.otherPeople.toLocaleString("en")} more. Search for one by name.</p>}</Facet>
          </div>
        ) : null}
        <div className="min-w-0">
          {page.isError && <ReadError what="The audit" error={page.error} onRetry={() => page.refetch()} retrying={page.isFetching} stale={!!d} className="mb-4" />}
          {page.isPending && <Loading what="the audit" />}
          <div ref={top} tabIndex={-1} className="outline-none" aria-busy={page.isFetching}>
            {d && (d.events.length === 0
              ? <EmptyState small title={filtered ? "No event matches this filter" : "No event yet"} action={filtered && <Button variant="normal" size="sm" onClick={clear}>Clear filter</Button>} />
              : <Table label="Events" head={["When", "Who", "What", "To what"]}>{d.events.map((e) => <Row key={e.id} e={e} />)}</Table>)}
          </div>
          {d && (
            <div className="mt-3 flex flex-wrap items-center gap-3">
              {before && <Button variant="normal" onClick={() => turn("")}><ArrowLeft aria-hidden /> Newest</Button>}
              {d.next > 0 && <Button variant="normal" disabled={page.isPlaceholderData} onClick={() => turn(String(d.next))}>Older <ArrowRight aria-hidden /></Button>}
              {d.oldest && <p className="text-small text-muted">It goes back to {until(d.oldest)}. {d.next === 0 && !filtered && "This is the last page."}</p>}
            </div>
          )}
        </div>
      </div>
    </>
  )
}

/** One filter: what it can be, with how many events each would leave. A phone shows three of them at first. */
function Facet({ title, all, picked, onPick, children }: { title: string; all: AuditCount[]; picked: string; onPick: (key: string) => void; children?: ReactNode }) {
  const [whole, setWhole] = useState(false)
  if (!all.length) return null
  const short = whole ? all : all.filter((x, i) => i < 8 || x.key === picked)
  return (
    <section aria-label={title}>
      <h2 className="part mb-1.5">{title}</h2>
      <ul>{short.map((x, i) => (
        <li key={x.key} className={whole || i < 3 || x.key === picked ? undefined : "max-sm:hidden"}><button type="button" aria-pressed={x.key === picked} disabled={!x.key} className={`flex min-h-9 w-full items-center justify-between gap-3 rounded px-2 text-left text-small ${x.key === picked ? "bg-active text-ink" : "text-ink hover:bg-control"}`} onClick={() => onPick(x.key === picked ? "" : x.key)}>
          <span className="min-w-0 [overflow-wrap:anywhere]"><Mailed>{x.name}</Mailed></span><span className="text-muted tabular-nums">{x.events.toLocaleString("en")}</span>
        </button></li>
      ))}</ul>
      {!whole && all.length > 3 && <Button variant="plain" size="sm" className={all.length > short.length ? "" : "sm:hidden"} onClick={() => setWhole(true)}>Show all {all.length}</Button>}
      {children}
    </section>
  )
}

/** A time in words, with its year once that is another one. */
const when = (t: string) => (new Date(t).getFullYear() === new Date().getFullYear() ? minute(t) : until(t))

const Ended = ({ e }: { e: AuditEvent }) => e.outcome !== "ok" && <> <Badge tone={e.outcome === "denied" ? "warn" : "bad"}>{e.outcome === "denied" ? "Refused" : "Failed"}</Badge></>

// A phone breaks a word that does not fit. A table gives its column the room of the longest one instead.
const WORDS = "[overflow-wrap:anywhere] sm:[overflow-wrap:break-word]"

/** An event, which opens in place. */
function Row({ e }: { e: AuditEvent }) {
  const [open, setOpen] = useState(false)
  const Mark = open ? ChevronDown : ChevronRight
  return (
    <Fragment>
      <tr>
        <td className="whitespace-nowrap"><time dateTime={e.at}>{when(e.at)}</time></td>
        <Cell label="Who"><span className={WORDS}><Mailed>{e.who || e.principal || "Nobody signed in"}</Mailed></span></Cell>
        <Cell label="What">
          <button type="button" className="inline-flex items-center gap-1 text-left font-semibold hover:text-accent" aria-expanded={open} onClick={() => setOpen(!open)}><Mark aria-hidden className="size-4 flex-none text-muted" /><span>{e.what}</span></button><Ended e={e} />
          {(e.times ?? 0) > 1 && <span className="block text-small text-muted">{e.times} times, last {when(e.last!)}</span>}
        </Cell>
        {e.to || e.why
          ? <Cell label="To what">{e.to && <span className={WORDS}><Mailed>{e.to}</Mailed></span>}{e.why && <span className={`block text-small text-muted ${WORDS}`}><Mailed>{e.why}</Mailed></span>}</Cell>
          : <NoCell />}
      </tr>
      {open && <tr><td colSpan={4}><Details e={e} /></td></tr>}
    </Fragment>
  )
}

/** An event as the audit keeps it, and what else the same request did. */
function Details({ e }: { e: AuditEvent }) {
  const same = useQuery({ queryKey: ["audit-request", e.correlation], queryFn: () => api<AuditPage>(`/api/audit?${new URLSearchParams({ correlation: e.correlation, limit: "50" })}`), enabled: !!e.correlation })
  const others = same.data?.events.filter((x) => x.id !== e.id) ?? []
  const facts: [string, ReactNode][] = [["Time", until(e.at)], ["Done by", e.principal || "Nobody signed in"], ["Action", e.action], ["Target", e.target], ["Reason", e.reason], ["Range in Ludus", e.ludusRangeId], ["Request", e.correlation]]
  return (
    <div className="grid gap-4 py-1.5 lg:grid-cols-2">
      <dl className="grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-1 text-small">{facts.map(([k, v]) => v && <Fragment key={k}><dt className="text-muted">{k}</dt><dd className="[overflow-wrap:anywhere]">{v}</dd></Fragment>)}</dl>
      <section aria-label="Of the same request" className="text-small">
        <h3 className="part mb-1.5">Of the same request</h3>
        <ReadState query={same} what="what else it did" />
        {same.data && (others.length ? <ul className="grid gap-1">{others.map((x) => <li key={x.id}>{x.what}{x.to && ` · ${x.to}`}<Ended e={x} /><span className="text-muted"> {when(x.at)}</span></li>)}</ul> : <p className="text-muted">Nothing else that the audit keeps.</p>)}
      </section>
    </div>
  )
}
