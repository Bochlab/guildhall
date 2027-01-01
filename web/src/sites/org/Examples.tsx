import { useMutation } from "@tanstack/react-query"
import { Plus, Trash2 } from "lucide-react"
import { useState } from "react"
import { Link, useSearchParams } from "react-router"
import { api } from "@/api/client"
import type { ExamplesRemoved, ExamplesRequest, Organization, OrgExample, OrgExamples } from "@/api/types"
import { Button, Note, ReadState } from "@/components/ui"
import { Window } from "@/components/Window"
import { plural } from "@/lib/course"
import { useAgain } from "@/shared/again"
import { teamPath } from "./parts"
import { useLive } from "@/shared/live"

/** The example teams of an Organization, for whoever runs all of it: those to add while it has nothing of its own, and those
 * to remove again. Without either it is not there. */
export function Examples({ top }: { top: Organization }) {
  const all = useLive<OrgExamples>(["org-examples", top.id], `/api/org/${top.id}/examples`)
  const [params, setParams] = useSearchParams()
  const [removing, setRemoving] = useState(false)
  const items = all.data?.items ?? [], here = items.filter((x) => x.teamId), more = all.data?.offered ? items.filter((x) => !x.teamId) : []
  const adding = params.get("examples") === "1" && more.length > 0
  const add = (on: boolean) => setParams((p) => { if (on) p.set("examples", "1"); else p.delete("examples"); return p }, { replace: true })
  if (all.data && !here.length && !more.length) return null
  return (
    <section className="panel" aria-labelledby="examples">
      <h2 id="examples" className="section-title">Example teams</h2>
      <ReadState query={all} what="example teams" />
      {here.length > 0 ? <>
        <p className="mb-3 text-small text-muted">They came with Guildhall. Change what you like: what you change, or what somebody joins, stays when you remove the examples.</p>
        <ul className="grid gap-1.5 text-small">{here.map((x) => <li key={x.key}><Link to={teamPath(x.teamId ?? 0)} className="font-semibold hover:text-accent">{x.name}</Link>{x.kept && <span className="block text-muted">Stays. {x.kept}</span>}</li>)}</ul>
      </> : more.length > 0 && <p className="text-small text-muted">See how teams, Work Roles, training and a Skillbook belong together, with five teams that you can change or remove again.</p>}
      {(here.length > 0 || more.length > 0) && <span className="mt-3.5 flex flex-wrap gap-2">
        {more.length > 0 && <Button type="button" variant="add" size="sm" onClick={() => add(true)}><Plus aria-hidden /> Add examples</Button>}
        {here.some((x) => !x.kept) && <Button type="button" variant="danger" size="sm" onClick={() => setRemoving(true)}><Trash2 aria-hidden /> Remove examples</Button>}
      </span>}
      {adding && <Add top={top} items={more} onClose={() => add(false)} />}
      {removing && <Remove top={top} here={here} onClose={() => setRemoving(false)} />}
    </section>
  )
}

/** Which of them to add, and what each brings. */
function Add({ top, items, onClose }: { top: Organization; items: OrgExample[]; onClose: () => void }) {
  const again = useAgain()
  const [left, setLeft] = useState<string[]>([])
  const keys = items.filter((x) => !left.includes(x.key)).map((x) => x.key)
  const missing = [...new Set(items.filter((x) => keys.includes(x.key)).flatMap((x) => x.missing))], trained = items.filter((x) => keys.includes(x.key) && x.courses.length && !x.missing.length).length
  const m = useMutation({ mutationFn: () => api(`/api/org/${top.id}/examples`, { keys } satisfies ExamplesRequest), onSuccess: () => { again(); onClose() } })
  return (
    <Window title="Add example teams" line={`To ${top.name}. Each has Work Roles with a short Skillbook, training and a target. Nobody is put into them.`} busy={m.isPending} onClose={onClose}>
      <form onSubmit={(e) => { e.preventDefault(); m.mutate() }}>
        <ul className="mt-3 grid gap-2">
          {items.map((x) => (
            <li key={x.key}>
              <label className="choice">
                <input type="checkbox" className="mt-0.5 size-4 flex-none" checked={!left.includes(x.key)} onChange={() => setLeft(left.includes(x.key) ? left.filter((k) => k !== x.key) : [...left, x.key])} />
                <span className="min-w-0 [overflow-wrap:anywhere]">
                  <b className="block">{x.name}</b>
                  <span className="block text-small">{x.qualifications.join(", ")}</span>
                  <span className="block text-small text-muted">{x.missing.length ? "Without training for now" : `Training: ${x.courses.join(", ")}${x.simulation ? `, and the Simulation ${x.simulation}` : ""}`}</span>
                </span>
              </label>
            </li>
          ))}
        </ul>
        {missing.length > 0 && <Note tone="warn" className="mt-3">{missing.length === 1 ? "This Course is" : "These Courses are"} not Public here yet: {missing.join(", ")}. An Admin publishes them in the Forge, under Ready-made. To have the training too, do that first.</Note>}
        {trained > 0 && <p className="mt-3 text-small text-muted">{plural(trained, "Path")} of this training will show in Learn, for everybody.</p>}
        {m.isError && <Note tone="bad" role="alert" className="mt-3">{m.error.message}</Note>}
        <div className="mt-4 flex justify-end gap-2"><Button type="button" variant="plain" disabled={m.isPending} onClick={onClose}>Cancel</Button><Button type="submit" disabled={m.isPending || !keys.length}>Add {plural(keys.length, "team")}</Button></div>
      </form>
    </Window>
  )
}

/** What goes and what stays, before anything does, and the same again once it is done if somebody joined meanwhile. */
function Remove({ top, here, onClose }: { top: Organization; here: OrgExample[]; onClose: () => void }) {
  const again = useAgain()
  const [asked] = useState(here) // what whoever confirms has read
  const go = asked.filter((x) => !x.kept), stay = asked.filter((x) => x.kept)
  const m = useMutation({ mutationFn: () => api<ExamplesRemoved>(`/api/org/${top.id}/examples/remove`, { keys: go.map((x) => x.key) } satisfies ExamplesRequest), onSuccess: (r) => { again(); if (!r.kept.length) onClose() } })
  const late = m.data?.kept ?? []
  return (
    <Window title={late.length ? "Some of them stay" : "Remove the examples?"} busy={m.isPending} onClose={onClose}>
      {late.length ? <Kept list={late} /> : <>
        <p className="text-ui">{new Intl.ListFormat("en").format(go.map((x) => x.name))} {go.length === 1 ? "goes" : "go"} for good, with {go.length === 1 ? "its" : "their"} Work Roles, Skillbooks and targets, and with the Paths and Scenarios that nothing else uses. Nobody is in {go.length === 1 ? "it" : "them"}.</p>
        {stay.length > 0 && <><h3 className="part mt-4 mb-2">These stay</h3><Kept list={stay} /></>}
      </>}
      {m.isError && <Note tone="bad" role="alert" className="mt-3">{m.error.message}</Note>}
      <div className="mt-4 flex justify-end gap-2">
        <Button type="button" variant={late.length ? "normal" : "plain"} disabled={m.isPending} onClick={onClose}>{late.length ? "Close" : "Cancel"}</Button>
        {!late.length && <Button type="button" variant="danger" disabled={m.isPending} onClick={() => m.mutate()}>Remove {plural(go.length, "team")}</Button>}
      </div>
    </Window>
  )
}

const Kept = ({ list }: { list: OrgExample[] }) => <ul className="grid gap-1.5 text-small">{list.map((x) => <li key={x.key}><b>{x.name}</b><span className="block text-muted">{x.kept}</span></li>)}</ul>
