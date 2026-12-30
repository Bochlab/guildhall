import { duration } from "@/lib/course"
import type { pathInfo } from "@/lib/paths"

export function PathFacts({ info }: { info: ReturnType<typeof pathInfo> }) {
  return <div className="grid gap-1 text-small text-muted [overflow-wrap:anywhere]">
    <p>Entry knowledge · {info.entry || "Not specified"}</p>
    <p>{info.equipment} · {info.minutes ? `${duration(info.minutes)} of estimated practice` : "Time unknown"}{info.partial && " · Open steps only"}</p>
    {!!info.roles.length && <p>For {info.roles.join(", ")}</p>}
    {!!info.topics.length && <p className="line-clamp-2">{info.topics.join(" · ")}</p>}
  </div>
}
