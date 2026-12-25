import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { Save } from "lucide-react"
import { useState, type FormEvent, type ReactNode } from "react"
import { api } from "@/api/client"
import type { OutsideRange, RangesPage, Settings as Limits, Status } from "@/api/types"
import { Button, Input, Note, PageHeader, ReadState } from "@/components/ui"
import { timeLeft } from "@/lib/countdown"
import { useLive } from "@/shared/live"

type Field = { key: "rangeLimit" | "serverBudgetGB" | "maxDeploys" | "rangeLifetimeHours" | "forgeLimitGB"; on: "rangeLimitOn" | "serverBudgetOn" | "maxDeploysOn" | "rangeLifetimeOn" | "forgeLimitOn"; label: string; unit: string; hint: string }

// Every limit has a switch. Those on Ranges are off on a fresh install: one person running their own server needs none of
// them. The Forge's is on, as a full volume stops everything.
const FIELDS: Field[] = [
  { key: "rangeLimit", on: "rangeLimitOn", label: "Range Limit", unit: "per person", hint: "Every Range counts until it is destroyed, powered off or not." },
  { key: "serverBudgetGB", on: "serverBudgetOn", label: "Server Budget", unit: "GB of RAM", hint: "What all Ranges together may use. Leave about 10% of the server's RAM free." },
  { key: "maxDeploys", on: "maxDeploysOn", label: "Simultaneous deploys", unit: "at once", hint: "More launches wait in the Launch Queue and start by themselves." },
  { key: "rangeLifetimeHours", on: "rangeLifetimeOn", label: "Range Lifetime", unit: "hours", hint: "Then Guildhall destroys the Range. Its owner is warned an hour before. Turning it on gives every Range the full time." },
]
const FORGE: Field = { key: "forgeLimitGB", on: "forgeLimitOn", label: "Forge storage", unit: "GB", hint: "What all revisions and releases may take. Past it nobody can save, upload or pull. Keep it well below the space the database has." }

const LINE = "How Guildhall works for everyone on this install."

const useSettings = () => useQuery({ queryKey: ["settings"], queryFn: () => api<Limits>("/api/settings") })

/** What Guildhall enforces on every launch, and how the server stands against it. */
export function LaunchLimits() {
  const qc = useQueryClient()
  const settings = useSettings()
  const save = useMutation({
    mutationFn: (s: Limits) => api("/api/settings", s),
    onSuccess: () => ["settings", "status", "ludus", "outside-ranges"].forEach((k) => qc.invalidateQueries({ queryKey: [k] })),
  })
  const s = settings.data

  return (
    <>
      <PageHeader title="Settings" line={LINE} />
      <ReadState query={settings} what="settings" />
      <div className="grid grid-cols-[minmax(0,1fr)] items-start gap-4.5 lg:grid-cols-[minmax(0,1fr)_minmax(340px,0.4fr)]">
        {s && (
          <LimitsForm key={JSON.stringify(limitsOf(s))} saved={limitsOf(s)} onSave={(v) => save.mutate(v)} busy={save.isPending} locked={settings.isError}>
            {save.isError && <Note tone="bad" role="alert">{save.error.message}</Note>}
            {save.isSuccess && <p role="status" className="text-small text-green">Saved.</p>}
          </LimitsForm>
        )}
        {s && <RightNow limits={s} />}
      </div>
    </>
  )
}

/** How a release gets to people. */
export function Publishing() {
  const settings = useSettings()
  return (
    <>
      <PageHeader title="Settings" line={LINE} />
      <ReadState query={settings} what="settings" />
      {settings.data && <SecondPerson s={settings.data} locked={settings.isError} />}
    </>
  )
}

/** The settings the limits form saves: without what has a page of its own, which a save leaves as it is. */
const limitsOf = (s: Limits): Limits => ({ ...s, secondPerson: undefined })

/** Whether someone who did not make a release approves it. It applies at once, on its own. */
function SecondPerson({ s, locked }: { s: Limits; locked: boolean }) {
  const qc = useQueryClient()
  const set = useMutation({ mutationFn: (secondPerson: boolean) => api("/api/settings", { ...limitsOf(s), instructorKeys: undefined, secondPerson } satisfies Limits), onSettled: () => qc.invalidateQueries() })
  return (
    <section className="panel max-w-3xl" aria-labelledby="publishing-title">
      <h2 id="publishing-title" className="section-title mb-2">Publishing</h2>
      <ul><Setting id="secondPerson" label="A second person approves every release" hint="Nobody approves what they helped to make. Turn it off when you work alone. New code for the Ludus server needs an Admin either way." on={!!s.secondPerson} disabled={locked || set.isPending} set={set.mutate} /></ul>
      {set.isError && <Note tone="bad" role="alert" className="mt-3">{set.error.message}</Note>}
    </section>
  )
}

/** A line with a switch, what it does, and with it a value. */
function Setting({ id, label, hint, on, disabled, set, children }: { id: string; label: string; hint: string; on: boolean; disabled?: boolean; set: (on: boolean) => void; children?: ReactNode }) {
  return (
    <li className="flex flex-wrap items-center gap-x-4 gap-y-2 border-b border-line py-3 last:border-0">
      <input id={id} type="checkbox" role="switch" className="switch" aria-describedby={`${id}-hint`} checked={on} disabled={disabled} onChange={(e) => set(e.target.checked)} />
      <div className="min-w-0 flex-1 basis-52">
        <label htmlFor={id} className="font-semibold">{label}</label>
        <p id={`${id}-hint`} className="text-small text-muted">{hint}</p>
      </div>
      {children && <div className="flex items-center gap-2 max-sm:pl-13">{children}</div>}
    </li>
  )
}

function LimitsForm({ saved, onSave, busy, locked, children }: { locked: boolean; saved: Limits; onSave: (s: Limits) => void; busy: boolean; children: ReactNode }) {
  const [v, setV] = useState(saved)
  const set = (patch: Partial<Limits>) => setV({ ...v, ...patch })
  const dirty = JSON.stringify(v) !== JSON.stringify(saved)
  const submit = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault()
    if (!locked) onSave(v)
  }
  const field = (f: Field) => (
    <Setting key={f.key} id={f.on} label={f.label} hint={f.hint} on={!!v[f.on]} set={(on) => set({ [f.on]: on })}>
      <Input id={f.key} type="number" min={1} step={1} required={v[f.on]} disabled={!v[f.on]} aria-label={`${f.label} in ${f.unit}`} aria-describedby={`${f.on}-hint`}
        value={v[f.key] || ""} onChange={(e) => set({ [f.key]: Number(e.target.value) })} className="w-20! text-right" />
      <span className="w-20 text-small text-muted">{f.unit}</span>
    </Setting>
  )
  return (
    <form onSubmit={submit} className="panel" aria-labelledby="limits-title">
      <h2 id="limits-title" className="section-title mb-2">Limits</h2>
      <ul>
        {FIELDS.map(field)}
        <Setting id="rangeExtension" label="Range extension" hint="Lets an owner extend a Range once, by another full lifetime." on={v.rangeExtension} disabled={!v.rangeLifetimeOn} set={(on) => set({ rangeExtension: on })} />
        <Setting id="trackOutsideRanges" label="Track Ranges made outside Guildhall" hint="Shows them read-only and counts their RAM. Guildhall never destroys one." on={v.trackOutsideRanges} set={(on) => set({ trackOutsideRanges: on })} />
        <Setting id="instructorKeys" label="Instructors may have a Ludus key" hint="With the key of their own Ludus user they work in Ludus past these limits. An Admin always may. Turned off, the keys Instructors have stop working." on={!!v.instructorKeys} set={(on) => set({ instructorKeys: on })} />
        {field(FORGE)}
      </ul>
      {!v.serverBudgetOn && <Note tone="warn" className="mb-3">No Server Budget: launches never wait for RAM, so a busy server can run out.</Note>}
      {v.serverBudgetOn && <Note tone={v.trackOutsideRanges ? "info" : "warn"} className="mb-3">{v.trackOutsideRanges
        ? "Of the Ranges made outside Guildhall it counts those with exactly one direct holder that it manages, and those nobody has access to, by the whole GB Ludus lists. Keep RAM free for the rest."
        : "Ranges made outside Guildhall are not counted: keep their RAM free below the Server Budget."}</Note>}
      <div className="flex flex-wrap items-center gap-3">
        <Button type="submit" disabled={busy || locked || !dirty}><Save aria-hidden /> {busy ? "Saving..." : "Save"}</Button>
        {dirty && <Button type="button" variant="plain" onClick={() => setV(saved)}>Discard changes</Button>}
        {!dirty && <span className="text-small text-muted">No unsaved changes.</span>}
        {children}
      </div>
    </form>
  )
}

/** What the limits look like on the server now. */
function RightNow({ limits }: { limits: Limits }) {
  const status = useQuery({ queryKey: ["status"], queryFn: () => api<Status>("/api/status") })
  const usage = status.data?.usage
  const list = useLive<RangesPage>(["ranges", "count"], "/api/ranges/page?limit=0")
  const tracked = !!limits.trackOutsideRanges
  const outside = useLive<OutsideRange[]>(["outside-ranges"], "/api/outside-ranges", { enabled: tracked })
  const count = (state: string) => list.data?.ranges.counts[state] ?? 0
  const ends = list.data?.nextEnd
  const pct = usage?.serverBudgetGB ? Math.min(100, (100 * usage.ramUsedGB) / usage.serverBudgetGB) : 0
  return (
    <section className="panel" aria-labelledby="now-title">
      <h2 id="now-title" className="section-title mb-3">Right now</h2>
      <ReadState query={status} what="server status" />
      <ReadState query={list} what="Ranges" />
      {tracked && <ReadState query={outside} what="Ranges made outside Guildhall" />}
      {usage && (
        <>
          <div className="flex justify-between text-small">
            <span>Server Budget</span>
            <b>{usage.serverBudgetGB ? `${usage.ramUsedGB} / ${usage.serverBudgetGB} GB` : `${usage.ramUsedGB} GB, no cap`}</b>
          </div>
          {usage.serverBudgetGB > 0 && (
            <div className={`prog my-2 ${pct >= 85 ? "hot" : ""}`} role="progressbar" aria-label="Server RAM in use"
              aria-valuenow={usage.ramUsedGB} aria-valuemin={0} aria-valuemax={usage.serverBudgetGB}>
              <i style={{ width: `${pct}%` }} />
            </div>
          )}
        </>
      )}
      {list.data && <dl className="mt-2 grid grid-cols-[1fr_auto] text-small [&>dd]:border-b [&>dd]:border-line [&>dd]:py-1.5 [&>dd]:text-right [&>dt]:border-b [&>dt]:border-line [&>dt]:py-1.5 [&>dt]:text-muted">
        <dt>Ranges in Guildhall</dt><dd>{list.data.ranges.total}</dd>
        <dt>Deploying</dt><dd>{count("launching") + count("deploying")}{limits.maxDeploysOn ? ` of ${limits.maxDeploys}` : ""}</dd>
        <dt>In the Launch Queue</dt><dd>{count("queued")}</dd>
        <dt>Failed</dt><dd className={count("failed") ? "text-danger" : ""}>{count("failed")}</dd>
        <dt>Made outside Guildhall</dt>
        <dd>{tracked ? outside.data?.length ?? "-" : "not tracked"}</dd>
        <dt>Next to end</dt><dd>{ends ? timeLeft(new Date(ends).getTime() - Date.now()) : "-"}</dd>
      </dl>}
      {usage?.serverBudgetGB ? <p className="mt-2.5 text-small text-muted">A launch that would go past the budget waits in the Launch Queue and starts by itself when room frees up.</p> : null}
    </section>
  )
}
