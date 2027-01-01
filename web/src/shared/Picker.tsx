import { Undo2, X } from "lucide-react"
import { type ReactNode, useState } from "react"
import { useQuery, type UseQueryResult } from "@tanstack/react-query"
import { api } from "@/api/client"
import type { PickPerson } from "@/api/types"
import { Avatar, Badge, Button, Label, Loading, nameOf, ReadError } from "@/components/ui"
import { pick, type Pickable, together } from "@/lib/pick"
import { ShowMore } from "./Listing"
import { useKept } from "./place"
import { SearchBox } from "./SearchBox"

export type Face = Pick<Pickable, "id" | "email" | "name" | "avatar">

/** Somebody's picture and name, with their address or another line under it. */
export function FaceOf({ p, line = p.email, size = 30, children }: { p: Face; line?: ReactNode; size?: number; children?: ReactNode }) {
  const name = nameOf(p.email, p.name)
  return (
    <span className="flex min-w-0 flex-1 items-center gap-2.5">
      <Avatar email={p.email} avatar={p.avatar} size={size} />
      <span className="min-w-0 [overflow-wrap:anywhere]"><b className="block leading-snug" title={p.email}>{name}</b>{line && <span className="block text-small text-muted">{line}</span>}{children}</span>
    </span>
  )
}

/** A few pictures, each over the edge of the one before. Whose they are stands beside it in words. */
export const Stacked = ({ who, max = 3, size = 28 }: { who: Omit<Face, "name">[]; max?: number; size?: number }) => (
  <span className="flex flex-none -space-x-2" aria-hidden>{who.slice(0, max).map((p) => <Avatar key={p.id} email={p.email} avatar={p.avatar} size={size} />)}</span>
)

/** Who is chosen, by account: the same person is there once, and stays through a search, a filter, another page of the list
 * and Back. name: which selection of the page it is. */
export function useSelection(name = "selected") {
  const [list, set] = useKept<Face[]>(name, [])
  const [before, setBefore] = useState<Face[]>()
  const to = (next: Face[]) => { setBefore(list); set(next) }
  const has = (id: number) => list.some((p) => p.id === id)
  return {
    list, has, ids: list.map((p) => p.id),
    toggle: (p: Face) => to(has(p.id) ? list.filter((x) => x.id !== p.id) : [...list, p]),
    add: (more: Face[]) => to([...list, ...more.filter((p, i) => !has(p.id) && more.findIndex((x) => x.id === p.id) === i)]),
    drop: (ids: number[]) => to(list.filter((p) => !ids.includes(p.id))),
    clear: () => to([]),
    undo: before && (() => { set(before); setBefore(undefined) }),
    /** Forgets it all, once it was used. */
    done: () => { set([]); setBefore(undefined) },
  }
}
export type Selection = ReturnType<typeof useSelection>

/** Everybody chosen, also those that the list beside it does not show now, each with a way out, and the last step undone. */
export function Selected({ of, shown, empty, children }: { of: Selection; shown: number[]; empty: ReactNode; children?: ReactNode }) {
  const hidden = of.list.filter((p) => !shown.includes(p.id)).length, n = of.list.length
  return (
    <section className="panel min-w-0" aria-labelledby="selected-title">
      <h2 id="selected-title" className="section-title">Selected <span className="count">{n}</span></h2>
      <p role="status" className="text-small text-muted">{!n ? empty : hidden ? `${hidden} of the ${n} ${hidden === 1 ? "is" : "are"} not in the list as it shows now.` : ""}</p>
      {n > 0 && (
        <ul aria-label="Selected people" className="-mx-1 mt-2 grid max-h-80 gap-1 overflow-y-auto px-1" tabIndex={n > 6 ? 0 : undefined}>
          {of.list.map((p) => (
            <li key={p.id} className="flex items-center gap-2 border-b border-line pb-1 last:border-0">
              <FaceOf p={p} />
              <Button type="button" variant="danger" size="icon-sm" onClick={() => of.toggle(p)}><X aria-hidden /><span className="sr-only">Take out {p.email}</span></Button>
            </li>
          ))}
        </ul>
      )}
      {(n > 0 || of.undo) && (
        <div className="mt-2.5 flex flex-wrap gap-2">
          {n > 0 && <Button type="button" variant="plain" size="sm" onClick={of.clear}>Clear all</Button>}
          {of.undo && <Button type="button" variant="plain" size="sm" onClick={of.undo}><Undo2 aria-hidden /> Undo</Button>}
        </div>
      )}
      {children}
    </section>
  )
}

/** Everybody a page of Teach may choose from. */
export const usePickable = (enabled = true) => useQuery({ queryKey: ["pickable"], queryFn: () => api<PickPerson[]>("/api/teach/choices"), enabled })

const STEP = 50

/** The one place to choose people from: a search that finds exact names first, a Class and an Organization to narrow it to,
 * and who is chosen beside it, or below it where there is no room. A person of several of them is there once. children: what to do with the selection. */
export function PeoplePicker({ query, selection: of, line, children }: { query: UseQueryResult<Pickable[]>; selection: Selection; line?: ReactNode; children?: ReactNode }) {
  const [search, setSearch] = useKept("pick search", "")
  const [group, setGroup] = useKept("pick class", "")
  const [organization, setOrganization] = useKept("pick organization", "")
  const [max, setMax] = useKept("pick max", STEP)
  const all = query.data ?? []
  const names = (f: (p: Pickable) => string[] | undefined) => [...new Set(all.flatMap((p) => f(p) ?? []))].sort((a, b) => a.localeCompare(b))
  const classes = names((p) => p.classes), organizations = names((p) => p.organizations)
  const found = pick(all, { search, group, organization })
  const shown = found.slice(0, max), free = together(found), staff = found.filter((p) => p.staff && !p.why && !of.has(p.id)).length
  const more = free.filter((p) => !of.has(p.id)).length, there = found.filter((p) => of.has(p.id))
  const narrow = (f: () => void) => { f(); setMax(STEP) }
  return (
    <div className="@container min-w-0">
    <div className="grid items-start gap-4 @3xl:grid-cols-[minmax(0,1fr)_minmax(16rem,22rem)]">
      <div className="grid min-w-0 gap-3">
        {line && <p className="text-small text-muted">{line}</p>}
        <div className="flex flex-wrap items-end gap-3">
          <div className="min-w-[min(100%,14rem)] flex-[2]"><span className="mb-1.5 block text-small font-semibold" aria-hidden>Find people</span><SearchBox label="Find people" placeholder="Name or email" value={search} onChange={(v) => narrow(() => setSearch(v))} /></div>
          {classes.length > 0 && <Filter label="Class" all="Every Class" of={classes} value={group} set={(v) => narrow(() => setGroup(v))} />}
          {organizations.length > 0 && <Filter label="Organization" all="Every Organization" of={organizations} value={organization} set={(v) => narrow(() => setOrganization(v))} />}
        </div>
        {query.isPending && <Loading what="the people" />}
        {query.isError && <ReadError what="The people" error={query.error} onRetry={() => query.refetch()} retrying={query.isFetching} stale={!!query.data} />}
        {query.data && <>
          <div className="flex flex-wrap items-center gap-2">
            <span role="status" className="mr-auto text-small text-muted">{found.length === all.length ? `${all.length} people` : `${found.length} of ${all.length} people`}{staff > 0 && (more > 0 || free.length > 0) && `. Tick staff one by one: ${staff} here`}</span>
            {there.length > 0 && <Button type="button" variant="plain" size="sm" onClick={() => of.drop(there.map((p) => p.id))}>Take these {there.length} out</Button>}
            {more > 0 && <Button type="button" variant="normal" size="sm" onClick={() => of.add(free)}>Select {found.length === all.length ? "all" : "these"} {more}</Button>}
          </div>
          {found.length === 0 ? <p className="panel none">Nobody matches. Try a part of the name or email, or another filter.</p> : (
            <ul aria-label="People to choose from" className="rows max-h-[28rem] overflow-y-auto">
              {shown.map((p) => (
                <li key={p.id}>
                  <label className="flex cursor-pointer items-center gap-3 px-3 py-2 hover:bg-hover has-checked:bg-active has-disabled:cursor-not-allowed">
                    <input type="checkbox" className="size-4.5 flex-none" checked={of.has(p.id)} disabled={!!p.why && !of.has(p.id)} onChange={() => of.toggle(p)} />
                    <FaceOf p={p}>
                      {p.why && <span className="block text-small text-muted sm:sr-only">{p.why}</span>}
                      {(!!p.classes?.length || !!p.organizations?.length) && <span className="block text-small text-muted">{[p.organizations?.join(", "), p.classes?.join(", ")].filter(Boolean).join(" · ")}</span>}
                    </FaceOf>
                    {p.why ? <span className="max-sm:hidden" aria-hidden><Badge tone="dim">{p.why}</Badge></span> : p.staff && <Badge tone="info">Staff</Badge>}
                  </label>
                </li>
              ))}
            </ul>
          )}
          <ShowMore shown={shown.length} total={found.length} step={STEP} onMore={() => setMax(max + STEP)} />
        </>}
      </div>
      <div className="@3xl:sticky @3xl:top-[calc(var(--top)+1rem)]"><Selected of={of} shown={found.map((p) => p.id)} empty="Tick people, and they gather here.">{children}</Selected></div>
    </div>
    </div>
  )
}

function Filter({ label, all, of, value, set }: { label: string; all: string; of: string[]; value: string; set: (v: string) => void }) {
  const id = `pick-${label.toLowerCase()}`
  return (
    <div className="min-w-[min(100%,10rem)] flex-1">
      <Label htmlFor={id} className="mb-1.5 text-small font-semibold">{label}</Label>
      <select id={id} className="input" value={value} onChange={(e) => set(e.target.value)}><option value="">{all}</option>{of.map((x) => <option key={x}>{x}</option>)}</select>
    </div>
  )
}

/** Finds one person and does one thing with them, such as naming an Owner. Nobody shows until something is typed. */
export function PersonFinder({ query, label, action, busy, onPick }: { query: UseQueryResult<Pickable[]>; label: string; action: string; busy?: boolean; onPick: (p: Pickable) => void }) {
  const [search, setSearch] = useState("")
  const found = search.trim() ? pick(query.data ?? [], { search }).slice(0, 6) : []
  return (
    <div className="grid gap-2">
      <div><span className="mb-1.5 block text-small font-semibold" aria-hidden>{label}</span><SearchBox label={label} placeholder="Name or email" value={search} onChange={setSearch} /></div>
      {query.isError && <ReadError what="The people" error={query.error} onRetry={() => query.refetch()} retrying={query.isFetching} />}
      {search.trim() && query.data && (found.length ? (
        <ul aria-label="People found" className="rows">
          {found.map((p) => <li key={p.id} className="flex flex-wrap items-center gap-2 px-3 py-2"><FaceOf p={p}>{p.why && <span className="block text-small text-muted">{p.why}</span>}</FaceOf>
            {!p.why && <Button type="button" variant="normal" size="sm" disabled={busy} onClick={() => { onPick(p); setSearch("") }}>{action}<span className="sr-only"> {p.email}</span></Button>}</li>)}
        </ul>
      ) : <p className="text-small text-muted">Nobody matches.</p>)}
    </div>
  )
}
