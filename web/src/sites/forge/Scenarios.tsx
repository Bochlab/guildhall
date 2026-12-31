import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { Flag, Network, Plus, Server } from "lucide-react"
import { useState } from "react"
import { Link } from "react-router"
import { api } from "@/api/client"
import type { Scenario } from "@/api/types"
import { Badge, Button, EmptyState, Input, Loading, Note, PageHeader, ReadError } from "@/components/ui"
import { mayEnter } from "@/lib/sites"
import { useMe } from "@/shared/me"
import { SearchBox } from "@/shared/SearchBox"

const base = "/api/forge/scenarios"
const kind = (s: Scenario) => (s.style === "course" ? "Course Lab" : s.courseId ? "Graded CTF" : "Range practice")
const cost = (s: Scenario) => s.vms + (s.vms === 1 ? " VM" : " VMs") + " · " + s.ram + " GB RAM per person"
const key = (s: Scenario) => [s.blueprintId, s.courseId, s.unit].join("/")
function matches(s: Scenario, query: string) {
  return [s.name, s.target, kind(s)].join(" ").toLowerCase().includes(query.trim().toLowerCase())
}

export function Scenarios() {
  const me = useMe()
  const list = useQuery({ queryKey: ["scenarios"], queryFn: () => api<Scenario[]>(base) })
  const [making, setMaking] = useState<Scenario | true | false>(false)
  const [filter, setFilter] = useState("")
  const rows = list.data?.filter((s) => matches(s, filter))
  if (making) return <Builder source={making === true ? undefined : making} close={() => setMaking(false)} />
  return (
    <>
      <PageHeader title="Scenarios" line="Design an exercise here. Schedule a Simulation in Teach when you have a group and a start time.">
        <Button
          onClick={() => {
            setFilter("")
            setMaking(true)
          }}
        >
          <Plus aria-hidden />
          New Scenario
        </Button>
      </PageHeader>
      {list.isPending ? (
        <Loading what="Scenarios" />
      ) : list.isError ? (
        <ReadError what="Scenarios" error={list.error} onRetry={() => list.refetch()} retrying={list.isFetching} />
      ) : !list.data.length ? (
        <EmptyState title="No Scenarios yet">Choose a published Range for practice or a graded activity.</EmptyState>
      ) : (
        <>
          <SearchBox className="mb-4 max-w-md" label="Find a Scenario or release" value={filter} onChange={setFilter} />
          {!rows?.length && (
            <EmptyState small title="No matching Scenarios">
              <button className="underline" onClick={() => setFilter("")}>
                Clear search
              </button>
            </EmptyState>
          )}
          <ul className="grid items-start gap-4 md:grid-cols-2 xl:grid-cols-3">
            {rows?.map((s) => (
              <li key={s.id} className="grid gap-3 rounded-lg border border-line bg-panel p-4 [overflow-wrap:anywhere]">
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <span className="inline-flex items-center gap-2 text-ui font-semibold text-accent">
                    {s.courseId ? <Flag aria-hidden size={18} /> : <Network aria-hidden size={18} />}
                    {kind(s)}
                  </span>
                  <Badge tone={s.vms ? "ok" : "warn"}>{s.vms ? "Ready to schedule" : "Unavailable"}</Badge>
                </div>
                <div>
                  <h2 className="font-display text-title font-bold">{s.name}</h2>
                  <p className="mt-1 line-clamp-2 text-ui text-muted">{s.description}</p>
                </div>
                <div className="rounded-md bg-control p-3 text-small">
                  <b>{s.target}</b>
                  <p className="mt-1 text-muted">
                    Revision {s.id}
                    {s.previous ? " · based on " + s.previous : ""}
                    {s.minutes ? " · about " + s.minutes + " min" : ""}
                  </p>
                  {s.vms ? (
                    <p className="mt-1 flex items-center gap-2 text-muted">
                      <Server size={15} aria-hidden />
                      {cost(s)}
                    </p>
                  ) : (
                    <Link className="block text-accent underline" to={s.courseId ? "/forge/library/courses" : "/forge/ranges"}>
                      Check the published version
                    </Link>
                  )}
                </div>
                <details>
                  <summary className="cursor-pointer text-ui font-semibold text-accent">Preview Scenario</summary>
                  <Preview name={s.name} description={s.description} target={s} />
                </details>
                <Button variant="plain" onClick={() => setMaking(s)}>
                  Create revision
                </Button>
                {mayEnter(me, "teach") && !!s.vms && (
                  <Button asChild variant="normal">
                    <Link to={"/teach/simulations?scenario=" + s.id}>Schedule Simulation</Link>
                  </Button>
                )}
              </li>
            ))}
          </ul>
        </>
      )}
    </>
  )
}

function Preview({ name, description, target }: { name: string; description: string; target?: Scenario }) {
  const [view, select] = useState("Before release")
  return (
    <section
      aria-label="Scenario preview"
      className="mt-3 grid min-w-0 gap-3 rounded-lg border border-line bg-control p-3 text-ui [overflow-wrap:anywhere]"
    >
      <div className="flex flex-wrap gap-2">
        {["Before release", "Live", "Staff only"].map((tab) => (
          <button type="button" key={tab} className="chip" aria-pressed={view === tab} onClick={() => select(tab)}>
            {tab}
          </button>
        ))}
      </div>
      {view === "Staff only" ? (
        target ? (
          <>
            <strong>{target.target}</strong>
            <p>{target.vms ? cost(target) : "Release unavailable"}</p>
            <p>Scheduling reserves no machines. Prepare the Ranges in Teach before opening access.</p>
          </>
        ) : (
          <p>Select an activity to review the resources.</p>
        )
      ) : (
        <>
          <h3 className="font-display text-lead font-bold">{name || "Exercise title"}</h3>
          <p className="whitespace-pre-wrap">{description || "Your advance briefing will appear here."}</p>
          {target?.minutes ? <span>About {target.minutes} minutes · untimed</span> : null}
          {target?.rules && <span>Rules · {target.rules}</span>}
          {target?.resources && <span>Resources · {target.resources}</span>}
          {view === "Live" && target?.task && (
            <ul className="grid gap-1">
              {target.task.checks?.map((k) => (
                <li key={k.key}>
                  {k.description} · {k.points} points {k.required && "· Required"}
                </li>
              ))}
            </ul>
          )}
          {view === "Live" ? (
            <p className="text-accent">
              {target?.courseId
                ? "Complete the graded Checks on your assigned Range."
                : "Open your own Range for practice. No score is recorded."}
            </p>
          ) : (
            <p className="text-muted">Your instructor will open access when the exercise begins.</p>
          )}
        </>
      )}
    </section>
  )
}

function Builder({ close, source }: { source?: Scenario; close: () => void }) {
  const cache = useQueryClient()
  const choices = useQuery({ queryKey: ["scenario-choices"], queryFn: () => api<Scenario[]>(base + "/choices") })
  const [name, setName] = useState(source?.name ?? "")
  const [description, setDescription] = useState(source?.description ?? "")
  const [rules, setRules] = useState(source?.rules ?? "")
  const [resources, setResources] = useState(source?.resources ?? "")
  const [minutes, setMinutes] = useState(source?.minutes?.toString())
  const [filter, setFilter] = useState("")
  const [choice, choose] = useState(source ? key(source) : "")
  const selected = choices.data?.find((c) => key(c) === choice)
  const estimate = Number(minutes ?? selected?.minutes ?? 0)
  const save = useMutation({
    mutationFn: () =>
      api(base, {
        previous: source?.id,
        rules,
        resources,
        minutes: estimate,
        name: name.trim(),
        description: description.trim(),
        blueprintId: selected?.blueprintId,
        courseId: selected?.courseId,
        unit: selected?.unit,
      }),
    onSuccess: async () => {
      await cache.invalidateQueries({ queryKey: ["scenarios"] })
      close()
    },
  })
  const visible = choices.data?.filter((c) => matches(c, filter))
  return (
    <>
      <PageHeader
        title={source ? "Revise Scenario · " + source.id : "New Scenario"}
        line="Choose one approved release. Changing your choice keeps your draft."
      />
      <div className="grid items-start gap-5 lg:grid-cols-2">
        <section className="panel grid min-w-0 gap-3">
          <h2 className="section-title">Exercise</h2>
          <SearchBox label="Search approved activities and designs" value={filter} onChange={setFilter} />
          {choices.isError && (
            <ReadError what="Published content" error={choices.error} onRetry={() => choices.refetch()} retrying={choices.isFetching} />
          )}
          {choices.isPending && <Loading what="published content" />}
          {choices.isSuccess && (
            <div className="grid max-h-96 gap-4 overflow-auto">
              {[true, false].map((graded) => {
                const rows = visible?.filter((c) => !!c.courseId === graded)
                return rows?.length ? (
                  <fieldset className="grid min-w-0 gap-2" key={String(graded)}>
                    <legend className="mb-2 font-semibold text-accent">{graded ? "Graded activities" : "Practice designs"}</legend>
                    {rows.map((c) => (
                      <label
                        key={key(c)}
                        className="flex cursor-pointer items-center gap-3 rounded-md border border-line p-3 has-checked:border-accent has-checked:bg-control"
                      >
                        <input type="radio" name="target" checked={choice === key(c)} onChange={() => choose(key(c))} />
                        <span className="min-w-0 [overflow-wrap:anywhere]">
                          <b>{c.target}</b>
                          <span className="block text-small text-muted">
                            {kind(c)} · {cost(c)}
                          </span>
                        </span>
                      </label>
                    ))}
                  </fieldset>
                ) : null
              })}
              {visible?.length === 0 && (
                <p>
                  {filter ? (
                    "No matches. Try another name."
                  ) : (
                    <Link to="/forge/ranges" className="underline">
                      Publish a Range design first
                    </Link>
                  )}
                </p>
              )}
            </div>
          )}
          {selected ? (
            <p className="text-small text-accent">Selected · {selected.target}</p>
          ) : (
            choice && <Note tone="warn">That release is unavailable. Select another to continue.</Note>
          )}
        </section>
        <section className="panel grid min-w-0 gap-3">
          <h2 className="section-title">Briefing</h2>
          {selected?.pilot && (
            <div className="grid gap-2 rounded-md border border-line bg-control p-3">
              <strong>The intranet is down</strong>
              <p className="text-ui text-muted">Start with a 45-minute investigation on Small network. Fills empty fields only.</p>
              <Button
                variant="normal"
                onClick={() => {
                  if (!name.trim()) setName("The intranet is down")
                  if (!description.trim())
                    setDescription(
                      "Staff can’t reach the intranet or the file site. Start on Kali. Record the gateway and file server addresses, restore both sites, verify name resolution and identify the extra service. Keep the firewall on.",
                    )
                  if (!rules.trim())
                    setRules(
                      "Work inside your assigned network. Submit both address files on Kali and the service code. Both sites must work to pass.",
                    )
                  if (!resources.trim())
                    setResources("Use the Kali terminal and the server logins provided at release. You can check your work as you go.")
                  if (!minutes) setMinutes("45")
                }}
              >
                Use outage briefing
              </Button>
            </div>
          )}
          <label className="grid gap-1">
            Scenario name
            <Input maxLength={160} value={name} onChange={(e) => setName(e.target.value)} />
          </label>
          <label className="grid gap-1">
            Description and instructions
            <textarea className="input min-h-28" maxLength={8000} value={description} onChange={(e) => setDescription(e.target.value)} />
          </label>
          <p className="text-small text-muted">Visible when scheduled. Leave out answers, keys and credentials.</p>
          <label className="grid gap-1">
            Estimated minutes
            <Input
              type="number"
              min={1}
              placeholder="Untimed"
              value={minutes ?? selected?.minutes ?? ""}
              onChange={(e) => setMinutes(e.target.value)}
            />
          </label>
          <label className="grid gap-1">
            Rules and prerequisites
            <textarea className="input" maxLength={4000} value={rules} onChange={(e) => setRules(e.target.value)} />
          </label>
          <label className="grid gap-1">
            Permitted resources
            <textarea className="input" maxLength={4000} value={resources} onChange={(e) => setResources(e.target.value)} />
          </label>
          {source && (
            <Note tone="info">Saving creates a new revision. Scheduled Simulations keep their original briefing and grading rules.</Note>
          )}
          <Preview name={name} description={description} target={selected && { ...selected, rules, resources, minutes: estimate }} />
          <div className="flex flex-wrap gap-2">
            <Button
              disabled={
                save.isPending ||
                !name.trim() ||
                !description.trim() ||
                !selected ||
                !Number.isInteger(estimate) ||
                estimate < 0 ||
                !choices.isSuccess
              }
              onClick={() => save.mutate()}
            >
              Save Scenario
            </Button>
            <Button variant="plain" disabled={save.isPending} onClick={close}>
              Cancel
            </Button>
          </div>
          {save.isError && (
            <Note tone="bad" role="alert">
              {save.error.message}{" "}
              <button className="underline" onClick={() => choices.refetch()}>
                Refresh choices
              </button>
            </Note>
          )}
        </section>
      </div>
    </>
  )
}
