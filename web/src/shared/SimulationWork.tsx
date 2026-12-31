import { useMutation, useQueryClient } from "@tanstack/react-query"
import { CheckCircle2, LifeBuoy, Send } from "lucide-react"
import { useRef, useState } from "react"
import { api } from "@/api/client"
import type { Simulation, SimulationAttempt, SimulationSeat } from "@/api/types"
import { Bar, Button, Input, nameOf, Note } from "@/components/ui"
import { useAnswers } from "@/lib/answers"
import { until } from "@/lib/format"
import { ready } from "@/lib/learning"
import { CourseMarkdown } from "./CourseMarkdown"
import { useMe } from "./me"
import { useLive } from "./live"

export const useRun = (id: number) =>
  useLive<Simulation[]>(["simulation", id], "/api/learn/simulations/" + id, { enabled: Number.isSafeInteger(id) && id > 0 })

const outcomes: Record<string, string> = {
  passed: "Passed",
  required: "Required Check missed",
  unsuccessful: "Not passed",
  technical: "Technical issue · no score",
  returned: "Returned · no score",
  waiting: "Waiting for grading",
  grading: "Grading",
}
export function result(a: SimulationAttempt) {
  const state = outcomes[a.outcome ?? ""] ?? "Pending"
  return ["passed", "required", "unsuccessful"].includes(a.outcome ?? "") ? (a.points ?? 0) + " / " + a.total + " · " + state : state
}

export function Evidence({ seat }: { seat: SimulationSeat }) {
  const rows = seat.attempts ?? []
  const counted = rows.find((a) => a.id === seat.counted)
  return (
    <div className="grid min-w-0 gap-2 text-ui">
      <p className="font-semibold text-accent">
        {counted ? "Counted · " + result(counted) : rows.length ? "No counted score yet" : "No submission"}
      </p>
      {!!counted?.total && <Bar label={"Counted score" + (seat.email ? " of " + seat.email : "")} value={counted.points ?? 0} max={counted.total} />}
      {rows.length > 0 && (
        <details>
          <summary className="cursor-pointer">Latest · {result(rows[0])}</summary>
          <ol className="mt-2 grid gap-2">
            {rows.map((a, i) => (
              <li key={a.id} className="rounded-md border border-line bg-control p-3">
                <b>Attempt {rows.length - i}</b> {a.id === seat.best && "· Best score "}
                {a.id === seat.counted && "· Counted"}
                <p>{result(a)}</p>
                <p className="text-small text-muted">{until(a.at!)}</p>
              </li>
            ))}
          </ol>
        </details>
      )}
      {seat.reviewedAt && (
        <div className="rounded-md bg-control p-3">
          <b>Instructor feedback · {until(seat.reviewedAt)}</b>
          <p className="whitespace-pre-wrap">{seat.feedback}</p>
        </div>
      )}
    </div>
  )
}

export function Help({ run }: { run: Simulation }) {
  const qc = useQueryClient()
  const help = run.seats[0]?.help
  const [task, pick] = useState("Connection")
  const send = useMutation({
    mutationFn: () => api("/api/learn/simulations/" + run.id + "/help", { task }),
    onSettled: () => qc.invalidateQueries({ queryKey: ["simulation", run.id] }),
  })
  return (
    <section id="instructor-help" className="grid min-w-0 scroll-mt-20 gap-2 rounded-lg border border-line bg-control p-4 text-ui">
      <h2 className="name inline-flex items-center gap-2">
        <LifeBuoy aria-hidden size={18} className="text-accent" />
        Instructor help
      </h2>
      {help && (
        <p role="status" className="text-gold">
          {help.resolved ? "Help resolved" : help.acknowledged ? "Help acknowledged" : "Help requested"} ·{" "}
          {until((help.resolved ?? help.acknowledged ?? help.requested)!)} · {help.task}
        </p>
      )}
      {(!help || help.resolved) && (
        <>
          <label className="grid min-w-0 gap-1">
            Where are you stuck?
            <select className="input min-w-0 max-w-full" value={task} onChange={(e) => pick(e.target.value)}>
              <option>Connection</option>
              <option>Briefing</option>
              {run.task?.checks?.map((k, i) => (
                <option key={k.key} value={k.key}>
                  {i + 1}. {k.description}
                </option>
              ))}
            </select>
          </label>
          <Button variant="normal" disabled={send.isPending} onClick={() => send.mutate()}>
            Request help
          </Button>
        </>
      )}
      {send.isError && (
        <Note tone="bad" role="alert">
          {send.error.message}
        </Note>
      )}
      <p className="text-small text-muted">
        If you’re waiting, contact {run.lead ? nameOf(run.lead.email, run.lead.name) : "your instructor"} directly and mention run {run.id}. Keep passwords private.
      </p>
    </section>
  )
}

export function Work({ run }: { run: Simulation }) {
  const task = run.task
  const seat = run.seats[0]
  return (
    <div className="grid min-w-0 gap-4 [overflow-wrap:anywhere]">
      {task && (
        <>
          <section className="grid min-w-0 gap-3">
            <h2 className="section-title">Your task · {task.title}</h2>
            <CourseMarkdown
              standalone
              courseId={0}
              path=""
              text={task.text?.replace(/^# (.+)\r?\n/, (line, title) => (title.trim() === task.title ? "" : line)) ?? ""}
              headingStart={3}
            />
          </section>
          <section className="grid gap-3">
            <h2 className="section-title">Checks · {task.checks?.reduce((n, k) => n + k.points, 0)} points</h2>
            <p className="text-ui">
              Reach {Math.round((task.passMark || 1) * 100)}% and pass every required Check. Retry while live. Your highest passing score counts,
              or your best score until you pass. Course progress and XP stay separate.
            </p>
            <Evidence seat={seat} />
            <Submit key={seat.rangeId} run={run} />
          </section>
        </>
      )}
      <Help run={run} />
    </div>
  )
}

function Submit({ run }: { run: Simulation }) {
  const seat = run.seats[0]
  const me = useMe()
  const [answers, answer] = useAnswers(me?.email ?? "", "simulation/" + run.id, seat.rangeId ?? 0, false)
  const action = useRef("")
  const qc = useQueryClient()
  const latest = seat.attempts?.[0]
  const submit = useMutation({
    mutationFn: () =>
      api<{ id: number }>("/api/learn/simulations/" + run.id + "/submit", {
        rangeId: seat.rangeId,
        action: (action.current ||= crypto.randomUUID()),
        answers,
      }),
    onSuccess: () => {
      action.current = ""
      return qc.invalidateQueries({ queryKey: ["simulation", run.id] })
    },
  })
  const grading = latest?.outcome === "grading" || latest?.outcome === "waiting"
  return (
    <div className="grid min-w-0 gap-3">
      {run.task?.checks?.map((k, i) => {
        const mark = latest?.outcome === "technical" ? undefined : latest?.results?.find((x) => x.key === k.key)
        const type = k.kind === "flag" || k.kind === "seeded_flag"
        return (
          <div key={k.key} className="grid min-w-0 gap-2 rounded-lg border border-line bg-control p-3 text-ui">
            <div className="flex flex-wrap items-center gap-2 text-small font-semibold">
              <span className="text-accent">
                Check {i + 1} · {k.points} points
              </span>
              {k.required && <span className="text-gold">Required</span>}
              {mark && (
                <span className="inline-flex items-center gap-1">
                  {mark.passed ? (
                    <>
                      <CheckCircle2 size={15} aria-hidden />
                      Passed
                    </>
                  ) : (
                    "Try again"
                  )}
                </span>
              )}
            </div>
            <p id={"prompt-" + i}>{k.description}</p>
            {type ? (
              <Input
                aria-labelledby={"prompt-" + i}
                autoComplete="off"
                spellCheck={false}
                value={answers[k.key] ?? ""}
                disabled={!ready(run) || submit.isPending}
                onChange={(e) => {
                  action.current = ""
                  answer(k.key, e.target.value)
                }}
              />
            ) : (
              <p className="text-small text-muted">Checked on your Range when you submit.</p>
            )}
            {k.hints?.map((h, n) => (
              <details key={n}>
                <summary className="cursor-pointer text-accent">Hint {n + 1}</summary>
                {h}
              </details>
            ))}
          </div>
        )
      })}
      {submit.isError && (
        <Note tone="bad" role="alert">
          {submit.error.message}
        </Note>
      )}
      <Button disabled={!ready(run) || grading || submit.isPending} onClick={() => submit.mutate()}>
        <Send aria-hidden />
        {grading ? "Grading…" : submit.isPending ? "Submitting…" : "Submit"}
      </Button>
      {latest && (
        <p role="status" className="text-ui">
          Latest attempt · {result(latest)}
        </p>
      )}
    </div>
  )
}

export function ConsoleWork({ id, range }: { id: number; range: number }) {
  const list = useRun(id)
  const run = list.data?.[0]
  return list.isSuccess && run && ready(run) && run.seats[0]?.rangeId === range ? (
    <>
      <h2 className="name mb-2">{run.name}</h2>
      <p className="mb-4 whitespace-pre-wrap">{run.description}</p>
      <Work run={run} />
    </>
  ) : (
    <p role="status">{list.isPending ? "Loading exercise…" : "Check access on your Simulation page."}</p>
  )
}
