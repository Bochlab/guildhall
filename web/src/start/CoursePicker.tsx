import { useQueryClient } from "@tanstack/react-query"
import { useEffect, useState, type ReactNode } from "react"
import { Link } from "react-router"
import { api } from "@/api/client"
import type { ReadyItem, ReadyMade, ReadySelection } from "@/api/types"
import { Button, Note, ReadState } from "@/components/ui"
import { ConfirmWindow } from "@/components/Window"
import { projectPath } from "@/lib/forge"
import { useForgeAct } from "@/sites/forge/act"
import { Replaces } from "@/sites/forge/Code"
import { READY, useReady } from "@/sites/forge/Offer"
import { Templates } from "@/sites/forge/Ready"

const groups = [
  ["ready", "Ready to publish"], ["published", "Published"], ["busy", "Going live"],
  ["ludus", "Needs Ludus"], ["template", "Waits for a template"],
  ["design", "Waits for its Range design"], ["other", "Already in the Forge"],
]

function CourseCard({ item, checked, toggle }: { item: ReadyItem; checked: boolean; toggle: () => void }) {
  const available = item.state === "ready"
  const Card = available ? "label" : "div"
  return (
    <li>
      <Card className={`block h-full overflow-hidden rounded-lg border-2 ${available ? "cursor-pointer hover:border-accent focus-within:ring-2 focus-within:ring-accent" : ""} ${checked ? "border-accent bg-active" : "border-line bg-panel"}`}>
        <img src={`/api/forge/ready/${item.slug}/banner`} alt="" className="pixelated h-24 w-full object-cover" />
        <span className="block p-4">
          <span className="flex items-start justify-between gap-2 font-display text-lead font-bold">
            {item.title}
            {available && <input type="checkbox" className="mt-0.5 size-5 shrink-0" aria-label={item.title} checked={checked} onChange={toggle} />}
          </span>
          <span className="mt-1 block text-small text-muted">{item.description}</span>
          {item.why && <span className="mt-2 block text-small text-gold [overflow-wrap:anywhere]">{item.why} {item.projectId > 0 && <Link to={projectPath(item.projectId)} className="underline">Open its project</Link>}</span>}
        </span>
      </Card>
    </li>
  )
}

const unique = (values: string[]) => [...new Set(values)]

export function CoursePicker({ children }: { children: ReactNode }) {
  useEffect(() => { document.title = "Your first Courses - Guildhall" }, [])
  const ready = useReady()
  const qc = useQueryClient()
  const [chosen, choose] = useState<string[]>([])
  const [review, setReview] = useState<ReadySelection>()
  const publish = useForgeAct((plan: ReadySelection) => api<ReadyMade>("/api/forge/ready/courses", plan), (data) => {
    qc.setQueryData(["ready-made"], data)
    choose([])
  })
  const d = ready.data
  const courses = d?.items.filter((x) => x.kind !== "design") ?? []
  const available = courses.filter((x) => x.state === "ready")
  const selected = available.filter((x) => chosen.includes(x.slug))
  const designs = unique(selected.flatMap((x) => x.uses))
  const code = unique(selected.flatMap((x) => x.code ?? []))
  const frame = "mx-auto w-full max-w-7xl px-4 sm:px-8"
  return (
    <div className="flex h-dvh flex-col">
      <main className="min-h-0 flex-1 overflow-y-auto" tabIndex={0} aria-labelledby="first-courses">
        <div className={`${frame} py-3 sm:py-6`}>
          {children}
          <h1 id="first-courses">Your first Courses</h1>
          <p className="mt-1 text-muted">{available.length ? "Select the Courses everyone can start now." : "Go to Guildhall when you’re ready."} You can add more later in <Link className="text-accent underline" to={READY}>Forge › Library › Ready-made</Link>.</p>
          <ReadState query={ready} what="the ready-made Courses" />
          {d && groups.map(([state, title]) => {
            const items = courses.filter((x) => x.state === state)
            if (!items.length) return null
            const all = selected.length === available.length
            return (
              <section key={state} className="my-6">
                <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
                  <h2 className="section-title">{title}</h2>
                  {state === "ready" && items.length > 1 && <Button variant="normal" size="sm" onClick={() => choose(all ? [] : items.map((x) => x.slug))}>{all ? "Clear selection" : "Select all"}</Button>}
                  {state === "ludus" && <Link to="/setup/ludus" className="text-small text-accent underline">Connect Ludus</Link>}
                </div>
                {state === "ludus" && d.problem && <Note tone="warn">{d.problem}</Note>}
                {state === "template" && <div className="mb-4 text-small">Ludus builds the VM templates in about an hour.<Templates d={d} admin /></div>}
                <ul aria-label={title} className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4">
                  {items.map((x) => <CourseCard key={x.slug} item={x} checked={state === "ready" && chosen.includes(x.slug)}
                    toggle={() => choose(chosen.includes(x.slug) ? chosen.filter((s) => s !== x.slug) : [...chosen, x.slug])} />)}
                </ul>
              </section>
            )
          })}
        </div>
      </main>
      <footer className="shrink-0 border-t bg-panel">
        <div className={`${frame} flex flex-wrap items-center justify-end gap-2 py-3 sm:gap-3 sm:py-4`}>
          <div role="status" className="mr-auto text-small max-sm:sr-only">{selected.length ? `${selected.length} selected` : publish.isSuccess ? "Published. Check the Course status above." : ""}</div>
          <Button asChild variant={selected.length ? "normal" : "primary"} className="h-11 max-sm:flex-1 max-sm:px-2">
            <Link to="/">Go to Guildhall{available.length > 0 && <span className="sr-only">. Not now</span>}</Link>
          </Button>
          {!!selected.length && d && <Button className="h-11 max-sm:flex-1 max-sm:px-2" onClick={() => {
            publish.reset()
            setReview({ digest: d.digest, courses: selected.map((x) => x.slug) })
          }}>Publish selected</Button>}
        </div>
      </footer>
      {review && <ConfirmWindow title="Publish these Courses?" action="Publish" tone="primary" busy={publish.isPending}
        disabled={review.digest !== d?.digest} onCancel={() => setReview(undefined)}
        onConfirm={() => publish.mutate(review, { onSuccess: () => setReview(undefined) })}>
        <p>Everyone who signs in can start {selected.map((x) => x.title).join(", ")}.</p>
        {!!designs.length && <p className="mt-3">Required Range designs will be published if needed. These Courses use {designs.join(", ")}.</p>}
        {!!code.length && <p className="mt-3 [overflow-wrap:anywhere]">This installs {code.join(", ")} on Ludus.</p>}
        <Replaces of={unique(selected.flatMap((x) => x.replaces ?? []))} />
        {publish.isError && <Note tone="bad" role="alert">{publish.error.message}</Note>}
        {review.digest !== d?.digest && <Note tone="warn" role="alert">What is ready has changed. Cancel and check your selection again.</Note>}
      </ConfirmWindow>}
    </div>
  )
}
