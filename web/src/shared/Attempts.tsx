import { Check } from "lucide-react"
import type { Attempt, StaffAttempt, StaffCheckResult } from "@/api/types"
import { Badge, Note } from "@/components/ui"
import { minute } from "@/lib/format"

/** Attempts at one Range Unit, newest first: when, how it did and its points. A staff read holds the evidence of each Check,
 * which opens under its line. An Exam's own taker sees only that each was received. */
export function Attempts({ list, label, exam = false }: { list: (Attempt | StaffAttempt)[]; label?: string; exam?: boolean }) {
  return (
    <ul className="grid gap-2" aria-label={label}>
      {list.map((a, i) => (
        <li key={a.id} className="rounded-md border border-line bg-control">
          {"courseVersion" in a ? (
            <details open={i === 0}>
              <summary className={`${LINE} cursor-pointer`}><Outcome a={a} /></summary>
              <Evidence a={a} />
            </details>
          ) : (
            <div className={LINE}>
              <Outcome a={a} exam={exam} />
              {(exam || a.givenBack) && a.note && <p className="basis-full text-small text-muted">{a.note}</p>}
            </div>
          )}
        </li>
      ))}
    </ul>
  )
}

const LINE = "flex flex-wrap items-center gap-2 px-2.5 py-2 text-small"

function Outcome({ a, exam = false }: { a: Attempt | StaffAttempt; exam?: boolean }) {
  const staff = "courseVersion" in a ? a : undefined
  return (
    <>
      <span className="text-small text-muted">{minute(a.createdAt)}</span>
      {a.givenBack ? <Badge tone="dim">Not counted</Badge> : exam ? <Badge tone="info">Received</Badge> : !a.gradedAt ? <Badge tone="dim">Grading</Badge> : a.passed ? <Badge tone="ok">Passed</Badge> : <Badge tone="bad">Not passed</Badge>}
      {!!a.xp && <span className="xpt">+{a.xp} XP</span>}
      {!!staff?.interrupted?.length && <Badge tone="warn">Logging interrupted</Badge>}
      <span className="ml-auto text-small">
        {a.gradedAt && !a.givenBack && `${a.points} / ${a.total} pts`}
        {staff && <span className="text-muted">{a.gradedAt && !a.givenBack && " · "}v{staff.courseVersion}{staff.sitting ? ` · sitting ${staff.sitting}` : ""}</span>}
      </span>
    </>
  )
}

function Evidence({ a }: { a: StaffAttempt }) {
  return (
    <>
      {a.note && <Note tone="warn" className="mx-2 my-2">{a.note}</Note>}
      {!!a.interrupted?.length && (
        <Note tone="warn" className="mx-2 mt-2">
          The logging the events Checks read was interrupted during this Attempt:
          <ul className="mt-1 list-disc pl-5 font-mono text-small">{a.interrupted.map((m) => <li key={m}>{m}</li>)}</ul>
        </Note>
      )}
      {a.results.length > 0 && <ul className="grid gap-1.5 border-t border-line p-2" aria-label="Check results">{a.results.map((r) => <ResultItem key={r.key} r={r} />)}</ul>}
    </>
  )
}

export const KIND: Record<string, string> = { flag: "Flag", seeded_flag: "Seeded flag", state: "VM state", events: "Events" }

/** One Check's result, with the Check, what it expected, and what was found. */
function ResultItem({ r }: { r: StaffCheckResult }) {
  const rows: [string, string | undefined][] = [["Expected", r.expected || (r.kind === "seeded_flag" ? "(not recorded)" : "")], ["Found", r.found || (r.kind === "state" || r.kind === "events" ? "" : "(no answer)")],
    ["Why", r.reason], ["VM", r.vm], ["Command", r.command]]
  return (
    <li className="rounded-md bg-control p-2 text-small">
      <div className="mb-1 flex flex-wrap items-center gap-1.5">
        {r.passed ? <Badge tone="ok"><Check aria-hidden /> Passed</Badge> : <Badge tone="bad">Failed</Badge>}
        <span className="bdg info">{KIND[r.kind] ?? r.kind}</span>
        {r.expect === "no_match" && <span className="bdg warn">Must not match</span>}
        {r.required && <span className="bdg warn">Required</span>}
        <span className="ml-auto text-small text-muted">{r.points} pts · {r.key}</span>
      </div>
      <p className="mb-1">{r.description}</p>
      <dl className="grid gap-0.5">
        {rows.filter(([, v]) => v).map(([label, v]) => (
          <div key={label}>
            <dt className="inline text-muted">{label}: </dt>
            <dd className={`inline whitespace-pre-wrap [overflow-wrap:anywhere] ${label === "Why" ? "" : "font-mono text-small"}`}>{v}</dd>
          </div>
        ))}
      </dl>
    </li>
  )
}
