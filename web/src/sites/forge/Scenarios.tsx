import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { Flag, Network, Plus } from "lucide-react"
import { useState } from "react"
import { Link } from "react-router"
import { api } from "@/api/client"
import type { Scenario } from "@/api/types"
import { Button, EmptyState, Input, Loading, Note, PageHeader, ReadError } from "@/components/ui"
import { mayEnter } from "@/lib/sites"
import { useMe } from "@/shared/me"
import { SearchBox } from "@/shared/SearchBox"

const base = "/api/forge/scenarios"

export function Scenarios() {
  const me = useMe()
  const list = useQuery({ queryKey: ["scenarios"], queryFn: () => api<Scenario[]>(base) })
  const [making, setMaking] = useState(false)
  return <>
    <PageHeader title="Scenarios" line="Choose a reusable lab for an instructor to run as a Simulation. Each participant gets a separate Range.">
      {!making && <Button onClick={() => setMaking(true)}><Plus aria-hidden />New Scenario</Button>}
    </PageHeader>
    {making ? <Builder close={() => setMaking(false)} /> : list.isPending ? <Loading what="Scenarios" /> :
      list.isError ? <ReadError what="Scenarios" error={list.error} onRetry={() => list.refetch()} retrying={list.isFetching} /> :
        !list.data.length ? <EmptyState title="No Scenarios yet">Start with a published Range design for practice or a CTF with graded Checks.</EmptyState> :
          <ul className="grid gap-4 md:grid-cols-2 xl:grid-cols-3">{list.data.map(s => <li key={s.id} className="panel flex min-w-0 flex-col items-start gap-3 [overflow-wrap:anywhere]">
            <span className="flex items-center gap-2 text-small text-accent">{s.courseId ? <><Flag size={18} />Graded CTF</> : <><Network size={18} />Range practice</>}</span>
            <h2>{s.name}</h2><p className="line-clamp-3 text-muted">{s.description}</p>
            <div className="mt-auto border-t border-line pt-3 text-small"><b>{s.target}</b>{!!s.vms && <p>{s.vms} VMs · {s.ram} GB RAM per person</p>}</div>
            {mayEnter(me, "teach") && !!s.vms && <Button asChild variant="normal"><Link to={`/teach/simulations?scenario=${s.id}`}>Schedule Simulation</Link></Button>}
          </li>)}</ul>}
  </>
}

function Builder({ close }: { close: () => void }) {
  const cache = useQueryClient()
  const choices = useQuery({ queryKey: ["scenario-choices"], queryFn: () => api<Scenario[]>(base + "/choices") })
  const [name, setName] = useState("")
  const [description, setDescription] = useState("")
  const [filter, setFilter] = useState("")
  const [selected, choose] = useState<Scenario>()
  const save = useMutation({
    mutationFn: () => api(base, { name: name.trim(), description: description.trim(), blueprintId: selected?.blueprintId, courseId: selected?.courseId, unit: selected?.unit }),
    onSuccess: async () => { await cache.invalidateQueries({ queryKey: ["scenarios"] }); close() },
  })
  const visible = choices.data?.filter(c => c.target.toLowerCase().includes(filter.trim().toLowerCase()))
  return <section className="panel grid items-start gap-5 md:grid-cols-2">
    <div className="grid gap-4">
      <h2>New Scenario</h2>
      <label className="grid gap-1">Scenario name<Input autoFocus maxLength={160} value={name} onChange={e => setName(e.target.value)} /></label>
      <label className="grid gap-1">Description and instructions<textarea className="input min-h-36" maxLength={8000} value={description} onChange={e => setDescription(e.target.value)} /></label>
      <p className="text-small text-muted">Participants see this when scheduled. Leave out answers, keys and credentials. Saving creates no machines.</p>
    </div>
    <fieldset className="grid min-w-0 gap-3">
      <legend className="mb-2 font-bold">Select a published Range or CTF unit</legend>
      <SearchBox label="Find a Range or CTF" value={filter} onChange={setFilter} />
      {choices.isError && <ReadError what="Published content" error={choices.error} onRetry={() => choices.refetch()} retrying={choices.isFetching} />}
      {choices.isPending && <Loading what="published content" />}
      <div className="grid max-h-80 gap-2 overflow-auto">
        {visible?.map(c => <label key={c.target + c.blueprintId + c.courseId + c.unit} className="flex cursor-pointer items-center gap-3 rounded-md border border-line p-3 has-checked:border-accent has-checked:bg-control">
          <input type="radio" name="target" checked={selected === c} onChange={() => choose(c)} />
          <span className="min-w-0 [overflow-wrap:anywhere]"><b>{c.target}</b><span className="block text-small text-muted">{c.courseId ? "CTF" : "Practice"} · {c.vms} VMs · {c.ram} GB RAM</span></span>
        </label>)}
      </div>
      {visible?.length === 0 && <p>{filter ? "No matches. Try a different name." : <Link to="/forge/ranges" className="underline">Publish a Range design first</Link>}</p>}
      {selected && <p className="text-small">Selected · {selected.target}</p>}
    </fieldset>
    <div className="flex flex-wrap items-center gap-2 md:col-span-2">
      <Button disabled={save.isPending || !name.trim() || !description.trim() || !selected || !choices.isSuccess} onClick={() => save.mutate()}>Save Scenario</Button>
      <Button variant="plain" disabled={save.isPending} onClick={close}>Cancel</Button>
      {save.isError && <Note tone="bad" role="alert">{save.error.message}</Note>}
    </div>
  </section>
}
