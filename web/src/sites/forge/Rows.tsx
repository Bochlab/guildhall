import { useQuery } from "@tanstack/react-query"
import { ArrowRight, GitBranch } from "lucide-react"
import { type ReactNode, useId } from "react"
import { Link } from "react-router"
import { api } from "@/api/client"
import type { Imported, Me, Project } from "@/api/types"
import { Badge, Note } from "@/components/ui"
import { KIND, projectPath, STATE, stateOf, stepOf } from "@/lib/forge"
import { plural } from "@/lib/course"
import { minute } from "@/lib/format"
import { isUnsaved } from "@/lib/unsaved"

/** Projects in one panel, each a link to its page. step: the step of its path the link opens, else where it is; repo names its repository. */
export function ProjectRows({ label, of, step, repo }: { label: string; of: Project[]; step?: (p: Project) => string; repo?: (p: Project) => string | undefined }) {
  const from = (p: Project) => { const url = repo?.(p); return url && ` · from ${url.replace(/^https?:\/\//, "")}` }
  const me = useQuery({ queryKey: ["me"], queryFn: () => api<Me>("/api/me") }).data
  return (
    <div className="@container"><ul aria-label={label} className="rows @min-[90rem]:grid @min-[90rem]:grid-cols-2 @min-[90rem]:*:-mt-px @min-[90rem]:*:border-t">
      {of.map((p) => (
        <li key={p.id} data-key={`${p.kind}:${p.slug}`}>
          <Link to={projectPath(p.id) + (step ? `?step=${step(p)}` : "")} className="way flex-wrap">
            <span className="min-w-0 flex-1 max-sm:basis-full">
              <b className="block [overflow-wrap:anywhere]">{p.title}</b>
              <span className="block text-small [overflow-wrap:anywhere] text-muted">
                {KIND[p.kind]} · saved by {p.savedBy}{p.savedByKey && " with an API key"}, {minute(p.savedAt)}{p.live > 0 && stepOf(p) < 4 && ` · release ${p.live} is live`}{from(p)}
              </span>
              {p.waits && <span className="block text-small text-gold">{p.state === "review" ? "Waits for your review" : p.state === "returned" ? "Sent back to you" : "Yours, approved and not live yet"}</span>}
            </span>
            <span className="acts">
            {isUnsaved(me?.email, p.id) && <Badge tone="warn">Unsaved changes</Badge>}
            {p.sourceId > 0 && <Badge tone="dim"><GitBranch aria-hidden /> Linked</Badge>}
            <Badge tone={p.state === "returned" || stepOf(p) > 0 ? STATE[p.state][1] : "dim"}>{p.state === "returned" ? STATE.returned[0] : stateOf(p)}</Badge>
            <ArrowRight className="size-4 text-muted max-sm:hidden" aria-hidden />
            </span>
          </Link>
        </li>
      ))}
    </ul></div>
  )
}

/** Projects under a title. none: what stands there without any. */
export function ProjectSection({ title, none, of, step }: { title: string; none?: ReactNode; of: Project[]; step?: (p: Project) => string }) {
  const id = useId()
  return <section aria-labelledby={id}><h2 id={id} className="section-title mb-2.5">{title}</h2>{of.length === 0 ? none : <ProjectRows label={title} of={of} step={step} />}</section>
}

/** What an archive, a repository or the starter content brought. children: what to do next. */
export function Brought({ from, list, children }: { from: string; list: Imported[]; children?: ReactNode }) {
  const changed = list.filter((i) => i.new)
  return (
    <Note tone={changed.length ? "ok" : "info"} className="mb-4">
      <p className="[overflow-wrap:anywhere]">{changed.length ? `${from} brought a new revision to ${plural(changed.length, "project")}.` : `${from} holds nothing new.`}</p>
      {changed.length > 0 && (
        <ul className="mt-1 flex flex-wrap gap-x-4 gap-y-1">
          {changed.map((i) => <li key={i.projectId}><Link to={projectPath(i.projectId)} className="font-semibold underline">{i.slug}</Link> <span className="text-muted">{KIND[i.kind]}, revision {i.revision}</span></li>)}
        </ul>
      )}
      {changed.length > 0 && children && <p className="mt-1">{children}</p>}
    </Note>
  )
}
