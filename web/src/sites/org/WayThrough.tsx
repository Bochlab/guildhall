import { useMutation, useQuery } from "@tanstack/react-query"
import { BookOpen, Pencil, Plus } from "lucide-react"
import { useState } from "react"
import { Link } from "react-router"
import { api } from "@/api/client"
import type { PipelineChoices, PipelineRequest, WorkRole } from "@/api/types"
import { Badge, Button, Label, Note, ReadState } from "@/components/ui"
import { Window } from "@/components/Window"
import { people, plural } from "@/lib/course"
import { day } from "@/lib/format"
import { useAgain } from "@/shared/again"
import { Steps, stepsOf, Training } from "@/shared/Standing"
import { bookPath, useOrg } from "./parts"

/** What a Work Role asks of somebody, for whoever decides in it: the way as a whole, its training with how many did each step,
 * and its Skillbook. */
export function WayThrough({ w }: { w: WorkRole }) {
  const [setting, setSetting] = useState(false)
  const book = w.book, next = w.preparing, steps = stepsOf(w.pipeline, book?.items ?? 0), asks = w.pipeline.steps.length > 0 || w.pipeline.hidden
  const active = w.people.filter((p) => p.state === "active"), partway = active.filter((p) => p.standing.stage === "signing").length, edits = w.owner && !w.archived
  return (
    <>
      <section aria-labelledby="way" className="grid min-w-0 grid-cols-[minmax(0,1fr)] gap-4">
        <h2 id="way" className="section-title">The way through it</h2>
        {steps.length > 1 && <Steps steps={steps} label="The way through it" />}
        {w.buildsOn && <p className="text-small text-muted">It usually stands on <b className="text-ink">{w.buildsOn.name}</b>. Whoever certifies is told who has that, and decides.</p>}
        <div className="grid items-start gap-4 lg:grid-cols-[minmax(0,3fr)_minmax(15rem,2fr)]">
          <section className="panel" aria-labelledby="training">
            <h3 id="training" className="section-title">Training</h3>
            {asks ? <>
              <Training p={w.pipeline} total={active.length} />
              <p className="mt-3 text-small text-muted">It opens no Course to anybody. Give Courses through a Class or Campaign, and plan Simulations in Teach.</p>
            </> : <p className="text-small text-muted">It asks for none: nobody becomes Qualified by themself. Choose a Path and Simulations, and whoever finishes them becomes Qualified.</p>}
            {edits && <Button type="button" variant={asks ? "edit" : "add"} size="sm" className="mt-3.5" onClick={() => setSetting(true)}>{asks ? <><Pencil aria-hidden /> Change the training</> : <><Plus aria-hidden /> Add training</>}</Button>}
          </section>
          <section className="panel" aria-labelledby="skillbook">
            <h3 id="skillbook" className="section-title">Skillbook</h3>
            {book ? <>
              <p className="flex flex-wrap items-center gap-2"><b>Version {book.number}</b><Badge tone="ok">In use</Badge></p>
              <p className="mt-1 text-small text-muted">{plural(book.items, "line item")}{book.publishedAt && `, since ${day(book.publishedAt)}`}. {partway ? `${people(partway)} ${partway === 1 ? "is" : "are"} partway.` : "Nobody is partway."}</p>
            </> : <p className="text-small text-muted">{next ? "None is in use yet." : "None yet. It says what somebody shows on the job before they work alone."}</p>}
            {next && <p className="mt-2 flex flex-wrap items-center gap-2"><b>Version {next.number}</b><Badge tone="warn">{next.state === "review" ? "Waits for approval" : "Being prepared"}</Badge></p>}
            {(book || next || !w.archived) && <Button asChild variant={book || next ? "normal" : "add"} size="sm" className="mt-3.5"><Link to={bookPath(w.id)}>{book || next ? <><BookOpen aria-hidden /> Open the Skillbook</> : <><Plus aria-hidden /> New Skillbook</>}</Link></Button>}
          </section>
        </div>
      </section>
      {setting && <SetTraining w={w} onClose={() => setSetting(false)} />}
    </>
  )
}

/** Chooses the Path and the Simulations of a Work Role, and what a certification usually stands on. */
function SetTraining({ w, onClose }: { w: WorkRole; onClose: () => void }) {
  const again = useAgain(), site = useOrg(w.kind === "certification")
  const choices = useQuery({ queryKey: ["work-role-choices", "pipeline"], queryFn: () => api<PipelineChoices>("/api/org/choices") })
  const had = w.pipeline.steps.filter((x) => x.kind === "simulation")
  const [path, setPath] = useState(w.pipeline.pathId), [runs, setRuns] = useState(had.map((x) => x.scenarioId!)), [on, setOn] = useState(w.buildsOn?.id ?? 0)
  const save = useMutation({ mutationFn: () => api(`/api/work-roles/${w.id}/pipeline`, { pathId: path, scenarioIds: runs, buildsOn: on, revision: w.revision } satisfies PipelineRequest), onSuccess: onClose, onSettled: again })
  const c = choices.data, chosen = c?.paths.find((p) => p.id === path)
  const scenarios = [...had.filter((x) => !c?.scenarios.some((s) => s.id === x.scenarioId)).map((x) => ({ id: x.scenarioId!, name: x.title })), ...(c?.scenarios ?? [])]
  const roles = site.data?.organizations.flatMap((o) => o.roles.filter((r) => r.kind === "role" && !r.archived)) ?? []
  return (
    <Window title={`Training for ${w.name}`} line="Whoever finishes all of it is Qualified from that day, in any order and wherever they did it. What somebody has done and the day they became Qualified stay, whatever you change here." busy={save.isPending} onClose={onClose}>
      <form className="mt-3 grid gap-4" onSubmit={(e) => { e.preventDefault(); save.mutate() }}>
        <ReadState query={choices} what="Paths and Scenarios" />
        {c && <>
          <div>
            <Label htmlFor="way-path" className="mb-1.5 text-small font-semibold">Path</Label>
            <select id="way-path" className="input" value={path} onChange={(e) => setPath(Number(e.target.value))}>
              <option value={0}>None</option>
              {path !== 0 && !chosen && <option value={path}>{w.pipeline.path || "The one it has now"}</option>}
              {c.paths.map((p) => <option key={p.id} value={p.id}>{p.title}</option>)}
            </select>
            {chosen && <p className="mt-1 text-small text-muted">{chosen.courses.join(", ")}</p>}
            {!c.paths.length && <p className="mt-1 text-small text-muted">No Path is published yet. Authors make them in the Forge.</p>}
          </div>
          <fieldset className="grid gap-2">
            <legend className="mb-1.5 text-small font-semibold">Simulations</legend>
            {scenarios.map((x) => <label key={x.id} className="flex items-center gap-2.5"><input type="checkbox" className="size-4.5" checked={runs.includes(x.id)} onChange={(e) => setRuns(e.target.checked ? [...runs, x.id] : runs.filter((r) => r !== x.id))} /> {x.name}</label>)}
            <p className="text-small text-muted">{scenarios.length ? "Somebody takes part, and whoever runs it approves what they did." : "No Scenario can be planned now. The Forge has them."}</p>
          </fieldset>
          {w.kind === "certification" && (
            <div>
              <Label htmlFor="way-on" className="mb-1.5 text-small font-semibold">It usually stands on</Label>
              <select id="way-on" className="input" value={on} onChange={(e) => setOn(Number(e.target.value))}>
                <option value={0}>Nothing</option>
                {on !== 0 && !roles.some((r) => r.id === on) && <option value={on}>{w.buildsOn?.name}</option>}
                {roles.map((r) => <option key={r.id} value={r.id}>{r.level ? `${r.name}, ${r.level}` : r.name}</option>)}
              </select>
              <p className="mt-1 text-small text-muted">Only a hint to whoever certifies: that level or above. It refuses nobody.</p>
            </div>
          )}
        </>}
        {save.isError && <Note tone="bad" role="alert">{save.error.message}</Note>}
        <div className="flex justify-end gap-2"><Button type="button" variant="plain" disabled={save.isPending} onClick={onClose}>Cancel</Button><Button type="submit" disabled={!c || save.isPending}>Save</Button></div>
      </form>
    </Window>
  )
}
