import type { ReactNode } from "react"
import { useQuery } from "@tanstack/react-query"
import { api } from "@/api/client"
import type { Me, OutsideRange, Range, Status } from "@/api/types"
import { Note, RankGem, ReadState } from "@/components/ui"
import { Detail } from "./Range"
import { useLive } from "./live"
import { Countdown, QueuePlace, RangeFor, StateBadge, useRankOf } from "./RangeState"

/** Says on a page of Ranges that Ludus does not answer. What an Admin has to do about it, the frame tells them on every page. */
export function LudusAway({ status }: { status?: Status }) {
  const me = useQuery({ queryKey: ["me"], queryFn: () => api<Me>("/api/me") }).data
  if (!status || status.ludusVersion || (status.ludusProblem && me?.isAdmin)) return null
  return (
    <Note tone="warn" role="status" className="mb-4">
      <b>Ludus does not answer.</b> A Range that runs goes on. Until Ludus is back none can be launched or powered on or off, a Reset or Destroy asked for now waits and is done then, and what shows is what Guildhall knew last.
    </Note>
  )
}

/** Ranges to pick from, then the picked one with every way into it. A list of one is only that one. everyone: with whose each is.
 * far: the picked one, when the list is only the beginning of a longer one, and more what shows more of that. */
export function RangeList({ list, label, at, far, more, onPick, everyone, stale }: {
  list: Range[]; label: string; at: string | null; far?: Range; more?: ReactNode; onPick: (r: Range) => void; everyone?: boolean; stale?: ReactNode
}) {
  const me = useQuery({ queryKey: ["me"], queryFn: () => api<Me>("/api/me") }).data
  const status = useQuery({ queryKey: ["status"], queryFn: () => api<Status>("/api/status") }).data
  const rankOf = useRankOf()
  const picked = list.find((r) => String(r.id) === at) ?? (list.length > 1 ? far : undefined) ?? list[0]
  return (
    <>
      <LudusAway status={status} />
      {list.length > 1 && <ul className="rows mb-5" aria-label={label}>
        {list.map((r) => (
          <li key={r.id}>
            <button type="button" disabled={!!stale} className="way" aria-pressed={picked?.id === r.id} onClick={() => onPick(r)}>
              <RankGem rank={rankOf(r)} small decorative />
              <span className="min-w-[min(100%,12rem)] flex-1">
                <b className="block">{r.blueprint}</b>
                <span className="block text-small text-muted">{everyone && `${r.owner} · `}{(r.course || !everyone) && <RangeFor r={r} />}{!!r.number && `${r.course || !everyone ? " · " : ""}Range ${r.number}`}</span>
                {r.warning && <span className="block text-small font-semibold text-gold">Ends within the hour</span>}
              </span>
              <span className="acts">
                <StateBadge state={r.state} />
                <QueuePlace r={r} />
                {r.state !== "destroying" && r.endsAt && <Countdown endsAt={r.endsAt} />}
              </span>
            </button>
          </li>
        ))}
      </ul>}
      {more}
      {picked && <Detail stale={stale} key={picked.id} r={picked} showOwner={me?.email !== picked.owner} canExtend={!!status?.usage.rangeExtension && !picked.extended} />}
    </>
  )
}

/** The person's Ranges made outside Guildhall, or with all everyone's, such as with a staff member's own Ludus key, while an Admin tracks them. Guildhall reads them
 * from Ludus about once a minute and only shows them: it never changes or destroys one. */
export function Outside({ all }: { all?: boolean }) {
  const me = useQuery({ queryKey: ["me"], queryFn: () => api<Me>("/api/me") }).data
  const tracked = !!useQuery({ queryKey: ["status"], queryFn: () => api<Status>("/api/status") }).data?.usage.outsideTracked
  const outside = useLive<OutsideRange[]>(["outside-ranges"], "/api/outside-ranges", { enabled: tracked })
  const list = ((tracked && outside.data) || []).filter((r) => all || r.owner === me?.email)
  const feedback = tracked && <ReadState query={outside} what="Ranges made outside Guildhall" stale={list.length > 0} />
  if (list.length === 0) return feedback
  return (
    <section className="mt-6" aria-labelledby="outside-title">
      <h2 id="outside-title" className="section-title mb-1.5">Made outside Guildhall</h2>
      <p className="mb-3 text-small text-muted">Ranges made directly in Ludus, shown read-only: manage them in Ludus. They count in the server's RAM, not toward your Range Limit.</p>
      {feedback}
      <ul className="rows" aria-label="Ranges made outside Guildhall">
        {list.map((r) => (
          <li key={r.rangeId} className="way">
            <div className="min-w-0 flex-1">
              <b>{r.rangeId}</b>
              <div className="text-small text-muted">{all && `${r.owner || "No owner in Ludus"} · `}Range {r.number} · network <code>10.{r.number}.0.0/16</code></div>
            </div>
            <div className="acts"><StateBadge state={r.state} /></div>
          </li>
        ))}
      </ul>
    </section>
  )
}
