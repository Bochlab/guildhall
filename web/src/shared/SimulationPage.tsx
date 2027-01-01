import { ArrowLeft, Crosshair, Flag, Monitor } from "lucide-react"
import { useEffect, useRef } from "react"
import { Link, useParams, useSearchParams } from "react-router"
import type { Range, Simulation } from "@/api/types"
import { Badge, Button, EmptyState, Loading, Note, PageHeader, ReadError } from "@/components/ui"
import { until } from "@/lib/format"
import { paused, ready, runState } from "@/lib/learning"
import { Detail } from "./Range"
import { Evidence, Help, useRun, Work } from "./SimulationWork"
import { Hero, runArt } from "./Art"
import { whoIsThere } from "./console/share"
import { useLive } from "./live"
import { FaceOf } from "./Picker"

export function SimulationPage() {
  const { id, slug, unit } = useParams()
  const [params] = useSearchParams()
  const runID = Number(id ?? params.get("simulation"))
  const list = useRun(runID)
  const run = list.data?.[0]
  const heading = useRef<HTMLHeadingElement>(null)
  useEffect(() => {
    heading.current?.focus()
  }, [run?.id])
  const arena = slug !== undefined
  const closed = run?.state === "ended"
  const back = "/simulations/" + runID
  const invalid = !Number.isSafeInteger(runID) || runID <= 0
  const outside = arena && (!run || closed || run.style !== "ctf" || run.slug !== slug || run.unit !== unit)
  return (
    <div className="mx-auto grid min-w-0 max-w-6xl gap-4 [overflow-wrap:anywhere]">
      {arena && (
        <Link className="inline-flex w-fit items-center gap-2 text-ui font-semibold text-accent hover:underline" to={back}>
          <ArrowLeft size={16} aria-hidden />
          Return to Simulation
        </Link>
      )}
      {list.isPending && !invalid ? (
        <Loading what="your briefing" />
      ) : list.isError ? (
        <ReadError what="Simulation" error={list.error} onRetry={() => list.refetch()} retrying={list.isFetching} />
      ) : !run || invalid || outside ? (
        <><PageHeader title="Simulation" />
        <EmptyState title={outside ? "Simulation access closed" : "Invitation unavailable"} action={<Button asChild variant="normal"><Link to="/simulations">Your Simulations</Link></Button>}>
          Check your account or contact your instructor. If you took part before, what you submitted is kept.
        </EmptyState></>
      ) : (
        <>
          <header><Hero src={runArt(run)}>
            <div className="flex flex-wrap items-center gap-3 text-small font-semibold text-accent">
              <Crosshair size={19} aria-hidden />
              SIMULATION · {run.id}
              <Badge tone={ready(run) ? "ok" : paused(run) && !closed ? "warn" : "dim"}>{run.cancelled ? "Cancelled" : closed ? "Simulation ended" : runState(run)}</Badge>
              <span className="text-muted">{run.style === "ctf" ? "Arena CTF" : run.style === "course" ? "Graded Lab" : "Practice"}</span>
            </div>
            <h1 id={"simulation-" + run.id} tabIndex={-1} ref={heading}>
              {run.name}
            </h1>
            <p className="text-ui text-muted">
              {until(run.startsAt)} · {Intl.DateTimeFormat().resolvedOptions().timeZone}
              {run.minutes ? " · About " + run.minutes + " min" : ""} · Untimed
            </p>
            {!run.cancelled && <p className="max-w-prose whitespace-pre-wrap">{run.description}</p>}
            {(arena || closed) && run.style === "ctf" && !run.cancelled && (
              <p className="flex flex-wrap items-center gap-2 text-ui">
                <Flag size={16} aria-hidden className="text-accent" />
                <b>Run {run.id} scoreboard</b>
                <span className="text-muted">{run.place ? "Your place · #" + run.place : "No score yet"}</span>
              </p>
            )}
          </Hero></header>
          {run.cancelled ? (
            <Note tone="info">Your instructor cancelled this session. No equipment will be opened.</Note>
          ) : closed ? (
            <section className="panel grid gap-3">
              <h2 className="section-title">Your result</h2>
              {!run.style ? (
                <p>Practice · no marks awarded</p>
              ) : (
                <>
                  <Evidence seat={run.seats[0]} />
                  {!run.seats[0].reviewedAt && !!run.seats[0].attempts?.length && (
                    <p className="text-ui text-muted">Awaiting instructor feedback</p>
                  )}
                </>
              )}
              <p className="text-ui text-muted">Access to this Range and submissions has closed.</p>
            </section>
          ) : paused(run) ? (
            <section className="panel grid gap-3">
              <h2 className="section-title">Your place is paused</h2>
              <p>Your instructor closed your access for now. Your Range, desktop and Submit open again as soon as they let you back in, and this page shows it by itself.</p>
              {!!run.style && <Evidence seat={run.seats[0]} />}
              {run.lead && <FaceOf p={run.lead} line="Ask them if you do not know why" />}
            </section>
          ) : (
            <Briefing run={run} arena={arena} />
          )}
        </>
      )}
    </div>
  )
}

function Briefing({ run, arena }: { run: Simulation; arena: boolean }) {
  const live = run.state === "live"
  const enter = live && run.style === "ctf" && !arena
  const id = run.seats[0]?.rangeId
  const range = useLive<Range>(["range", String(id)], "/api/ranges/" + id, { enabled: ready(run) && !enter })
  const working = live && !enter && !!run.task
  return (
    <div
      className={
        "grid min-w-0 items-start gap-4 " +
        (working ? "lg:grid-cols-[minmax(20rem,0.77fr)_minmax(0,1fr)]" : "lg:grid-cols-[minmax(0,1fr)_minmax(20rem,0.7fr)]")
      }
    >
      <div
        className={
          "grid min-w-0 gap-4 " +
          (working ? "lg:sticky lg:top-[calc(var(--top)+1rem)] lg:max-h-[calc(100dvh-var(--top)-2rem)] lg:overflow-y-auto lg:pr-1" : "")
        }
      >
        {enter && !ready(run) && (
          <Note tone="warn">Your Range is unavailable. Request help here or read the challenge in Arena while you wait.</Note>
        )}
        {enter && (
          <section className="panel grid gap-3">
            <h2 className="section-title">Your challenge</h2>
            <h3 className="name">{run.task?.title}</h3>
            <p>
              {run.task?.checks?.length} Checks · {run.task?.checks?.reduce((n, k) => n + k.points, 0)} points
            </p>
            <Button asChild>
              <Link to={"/arena/" + encodeURIComponent(run.slug!) + "/" + encodeURIComponent(run.unit!) + "?simulation=" + run.id}>
                <Flag aria-hidden />
                Open in Arena
              </Link>
            </Button>
          </section>
        )}
        {live && !enter && (
          <section className="grid min-w-0 gap-3">
            {!!run.watchers?.length && <Note tone="warn" role="status">{whoIsThere(run.watchers)}</Note>}
            {ready(run) ? (
              range.isError ? (
                <ReadError what="Your Range" error={range.error} onRetry={() => range.refetch()} retrying={range.isFetching} />
              ) : range.data?.simulationId === run.id && range.data.state === "deployed" ? (
                <Detail r={range.data} canExtend={false} compact showOwner={false} showInstructions={false} />
              ) : (
                <Loading what="your Range" />
              )
            ) : (
              <Note tone="warn">
                Your instructor needs to {run.seats[0]?.state === "failed" ? "retry the deployment" : "finish preparing your Range"}. This page
                updates automatically. Request help if you’re waiting.
              </Note>
            )}
          </section>
        )}
        <section className="panel grid min-w-0 gap-3">
          {working && (
            <a className="w-fit font-semibold text-accent underline" href="#instructor-help">
              Request instructor help
            </a>
          )}
          <h2 className="section-title">
            <Monitor size={17} aria-hidden /> Session details
          </h2>
          {run.lead ? <FaceOf p={run.lead} line="Leads this session" /> : <p>Your training team is choosing who leads this session. It goes on meanwhile.</p>}
          {!live && <p>Your instructor opens access when the group is ready. Check back here if the scheduled time passes.</p>}
          <p className="whitespace-pre-wrap">
            <b>Rules</b> · {run.rules || "Work only on your assigned Range."}
          </p>
          <p className="whitespace-pre-wrap">
            <b>Resources</b> · {run.resources || "Use the supplied workstation and instructions."}
          </p>
          <p className="text-ui text-muted">
            Your instructor manages the Range and can see readiness, machines, help requests and results. While you have the
            Workstation open in the browser, they can watch its screen and help on it. {run.watchersShown ? "You are told who watches, helps or connects" : "You are told who helps or connects, and not who only watches"},
            and no picture is kept. Access ends with the session.
          </p>
        </section>
      </div>
      <section className="panel grid min-w-0 gap-4">
        {live && !enter && run.task ? (
          <Work run={run} />
        ) : (
          <>
            <h2 className="section-title">{live ? "Support" : "Before you start"}</h2>
            {!live && (
              <p>{run.style ? "Your instructions and graded Checks appear at release." : "This is a practice session. No score is recorded."}</p>
            )}
            <Help run={run} />
          </>
        )}
      </section>
    </div>
  )
}
