import { useState } from "react"
import type { Course } from "@/api/types"
import { Button, Input, Label, Note } from "@/components/ui"

type Plan = { title: string; goal: string; courses: string[] }

function readPlan(text: string): Plan {
  const plan: unknown = JSON.parse(text)
  if (!plan || typeof plan !== "object" || !("kind" in plan) || plan.kind !== "campaign") {
    throw new Error("Choose a Campaign plan with a title, goal and ordered Courses.")
  }
  if (Object.keys(plan).some(key => !["kind", "title", "goal", "courses", "classIds"].includes(key))) {
    throw new Error("Remove extra fields. A plan carries only the kind, title, goal, courses and an optional empty classIds list.")
  }
  if ("classIds" in plan && (!Array.isArray(plan.classIds) || plan.classIds.length)) {
    throw new Error("Leave classIds empty. Choose the Class in Teach.")
  }
  if (!("title" in plan) || typeof plan.title !== "string" || !plan.title.trim() || plan.title.length > 200 || /[\r\n]/.test(plan.title)) {
    throw new Error("Give the plan a one-line title of up to 200 characters.")
  }
  if (!("goal" in plan) || typeof plan.goal !== "string" || !plan.goal.trim() || plan.goal.length > 2000) {
    throw new Error("Give the plan a goal of up to 2,000 characters.")
  }
  if (!("courses" in plan) || !Array.isArray(plan.courses) || plan.courses.length < 2 ||
    !plan.courses.every(slug => typeof slug === "string" && slug.trim() && slug.trim() === slug)) {
    throw new Error("List at least two Course slugs in order.")
  }
  if (new Set(plan.courses).size !== plan.courses.length) throw new Error("List each Course only once.")
  return { title: plan.title.trim(), goal: plan.goal.trim(), courses: plan.courses }
}

/** Only fills the editable part of a new Campaign. Eligibility follows the live Course picker, even after a refresh. */
export function CampaignPlan({ fits, locked, apply }: { fits: Map<string, Course>; locked: boolean; apply: (plan: Plan) => void }) {
  const [plan, setPlan] = useState<Plan>()
  const [reading, setReading] = useState(false)
  const [error, setError] = useState("")
  async function choose(file?: File) {
    setPlan(undefined)
    setError("")
    if (!file) return
    setReading(true)
    try {
      if (file.size > 1024 * 1024) throw new Error("Choose a plan of 1 MiB or less.")
      setPlan(readPlan(await file.text()))
    } catch (e) {
      setError(e instanceof SyntaxError ? "This file does not contain valid JSON." : e instanceof Error ? e.message : "Could not read this file.")
    } finally {
      setReading(false)
    }
  }
  const missing = plan?.courses.filter(slug => !fits.has(slug)) ?? []
  return <details className="mb-3 rounded-md border bg-control px-3 py-2">
    <summary className="cursor-pointer font-semibold">Load a Campaign plan</summary>
    <div className="mt-2 grid min-w-0 gap-2 text-small [overflow-wrap:anywhere]">
      <p className="text-muted">Preview the title, goal and Course order here. Choose the Class and dates in the form.</p>
      <Label htmlFor="cmp-plan">Campaign JSON file</Label>
      <Input id="cmp-plan" type="file" accept=".json,application/json" className="min-w-0" disabled={locked || reading}
        onChange={e => choose(e.target.files?.[0])} />
      {error && <Note tone="bad" role="alert">{error}</Note>}
      {plan && !locked && (missing.length
        ? <Note tone="warn" role="alert">
          {missing.length === 1 ? "One Course is unavailable." : missing.length + " Courses are unavailable."}
          <ul className="my-1 list-disc pl-5">{missing.slice(0, 10).map(slug => <li key={slug}>{slug.length > 120 ? slug.slice(0, 120) + "…" : slug}</li>)}</ul>
          {missing.length > 10 && <p>Showing the first ten.</p>}
          Check the slugs and live releases. Exams cannot join a Campaign.
        </Note>
        : <div className="grid gap-1.5" aria-live="polite">
          <b>{plan.title}</b>
          <p className="whitespace-pre-wrap">{plan.goal}</p>
          <ol className="list-decimal pl-5">{plan.courses.map(slug => <li key={slug}>{fits.get(slug)?.title} ({slug})</li>)}</ol>
          <p>Use plan replaces the title, goal and Course order below. Review them before assigning.</p>
        </div>)}
      <div><Button type="button" variant="normal" disabled={!plan || locked || !!missing.length} onClick={e => {
        if (!plan) return
        apply(plan)
        e.currentTarget.closest("details")!.open = false
        document.getElementById("cmp-title")?.focus()
      }}>Use plan</Button></div>
    </div>
  </details>
}
