import { ArrowRight, Flag, GitBranch } from "lucide-react"
import { type ReactNode, useId } from "react"
import { Link } from "react-router"
import type { Imported, Project } from "@/api/types"
import { Badge, nameOf, Note } from "@/components/ui"
import { fileUrl, KIND, projectPath } from "@/lib/forge"
import { plural } from "@/lib/course"
import { minute } from "@/lib/format"
import { isUnsaved } from "@/lib/unsaved"
import { useMe } from "@/shared/me"
import { BlueprintArt, CARDS } from "@/shared/Art"
import { FaceOf } from "@/shared/Picker"
import { Stats } from "@/components/more"
import { Standing } from "./Standing"

/** Projects in one panel, each a link to its page. repo names its repository. */
export function ProjectRows({ label, of, repo }: { label: string; of: Project[]; repo?: (p: Project) => string | undefined }) {
  const from = (p: Project) => { const url = repo?.(p); return url && ` · from ${url.replace(/^https?:\/\//, "")}` }
  const me = useMe()
  return (
    <div className="@container"><ul aria-label={label} className="rows @min-[90rem]:grid @min-[90rem]:grid-cols-2 @min-[90rem]:*:-mt-px @min-[90rem]:*:border-t">
      {of.map((p) => (
        <li key={p.id} data-key={`${p.kind}:${p.slug}`}>
          <Link to={projectPath(p.id)} className="way flex-wrap">
            <span className="min-w-0 flex-1 max-sm:basis-full">
              <b className="block [overflow-wrap:anywhere]">{p.title}</b>
              <span className="block text-small [overflow-wrap:anywhere] text-muted">
                {KIND[p.kind]} · saved by {nameOf(p.savedBy)}{p.savedByKey && " with an API key"}, {minute(p.savedAt)}{from(p)}
              </span>
              {p.waits && p.state === "returned" && <span className="block text-small text-gold">Sent back to you</span>}
            </span>
            <span className="acts">
            {isUnsaved(me?.email, p.id) && <Badge tone="warn">Unsaved changes</Badge>}
            {p.reports > 0 && <Badge tone="warn"><Flag aria-hidden /> {plural(p.reports, "report")}</Badge>}
            {p.sourceId > 0 && <Badge tone="info"><GitBranch aria-hidden /> Linked</Badge>}
            <Standing p={p} under={label} />
            <ArrowRight className="size-4 text-muted max-sm:hidden" aria-hidden />
            </span>
          </Link>
        </li>
      ))}
    </ul></div>
  )
}

/** Projects under a title, with a line on them. none: what stands there without any. */
export function ProjectSection({ cards, title, line, none, of, repo }: { cards?: Project["kind"] | false; title: string; line?: string; none?: ReactNode; of: Project[]; repo?: (p: Project) => string | undefined }) {
  const id = useId()
  return <section aria-labelledby={id}><h2 id={id} className={`section-title ${line ? "mb-1" : "mb-2.5"}`}>{title}</h2>{line && <p className="mb-2.5 text-small text-muted">{line}</p>}{of.length === 0 ? none : cards === "design" ? <DesignCards label={title} of={of} /> : cards ? <CourseCards label={title} of={of} /> : <ProjectRows label={title} of={of} repo={repo} />}</section>
}

/** What an archive or a repository brought. */
export function Brought({ from, list }: { from: string; list: Imported[] }) {
  const changed = list.filter((i) => i.new)
  return (
    <Note tone={changed.length ? "ok" : "info"} className="mb-4">
      <p className="[overflow-wrap:anywhere]">{changed.length ? `${from} brought a new revision to ${plural(changed.length, "project")}.` : `${from} holds nothing new.`}</p>
      {changed.length > 0 && (
        <ul className="mt-1 flex flex-wrap gap-x-4 gap-y-1">
          {changed.map((i) => <li key={i.projectId}><Link to={projectPath(i.projectId)} className="font-semibold underline">{i.slug}</Link> <span className="text-muted">{KIND[i.kind]}, revision {i.revision}</span></li>)}
        </ul>
      )}
    </Note>
  )
}

function CourseCards({ label, of }: { label: string; of: Project[] }) {
  const me = useMe()
  return <ul className="rows grid! grid-cols-[repeat(auto-fill,minmax(min(100%,14rem),1fr))] gap-4 border-0! [background:none]! before:hidden after:hidden" aria-label={label}>
    {of.map(p => <li key={p.id} data-key={`course:${p.slug}`} className="border-0!">
      <Link className="group flex h-full flex-col overflow-hidden rounded-lg border border-line bg-panel hover:border-accent" to={projectPath(p.id) + "?tab=learner"}>
        <img loading="lazy" className="pixelated aspect-[2.4] w-full object-cover" alt="" src={p.banner ? fileUrl(p.id, p.revision, `courses/${p.slug}/banner.png`) : "/art/banner-generic.png"} />
        <div className="grid gap-2 p-3">
          <b className="text-body [overflow-wrap:anywhere] group-hover:text-accent">{p.title || p.slug}</b>
          <div className="flex flex-wrap items-center gap-1 text-small text-muted">
            {!!p.live && <span>Live v{p.live}</span>}
            <Standing p={p} under={label} />
            {isUnsaved(me?.email, p.id) && <Badge tone="warn">Unsaved changes</Badge>}
            {p.reports > 0 && <Badge tone="warn">{plural(p.reports, "report")}</Badge>}
            {p.sourceId > 0 && <Badge tone="info">Linked</Badge>}
          </div>
        </div>
      </Link>
    </li>)}
  </ul>
}

/** Range designs as cards: what each looks like, what one Range of it takes, what uses it and where it stands. */
function DesignCards({ label, of }: { label: string; of: Project[] }) {
  const me = useMe()
  return <ul className={CARDS} aria-label={label}>
    {of.map((p) => {
      const d = p.design
      const uses = d ? [d.courses && plural(d.courses, "Course"), d.scenarios && plural(d.scenarios, "Scenario")].filter(Boolean) : []
      return <li key={p.id} data-key={`design:${p.slug}`} className="flex">
        <Link className="bp" to={projectPath(p.id)}>
          <BlueprintArt b={{ id: d?.blueprintId ?? 0, banner: !!d?.banner, tags: d?.tags ?? [], vms: (d?.templates ?? []).map((template) => ({ template })) }} />
          <div className="flex flex-1 flex-col gap-3 px-3.5 pt-3 pb-3.5 [overflow-wrap:anywhere]">
            <b className="font-display text-lead">{p.title || p.slug}</b>
            {d ? <Stats of={[[d.vms, d.vms === 1 ? "VM" : "VMs"], [Number(d.ram.toFixed(1)) + " GB", "RAM"], [d.courses + d.scenarios, d.courses + d.scenarios === 1 ? "use" : "uses"]]} /> : <p className="text-small text-gold">Its range config cannot be read yet. Open it to see why.</p>}
            {d && <p className="text-small text-muted">{uses.length ? `In ${uses.join(" and ")}` : "Nothing uses it yet"}</p>}
            <div className="flex flex-wrap items-center gap-1.5">
              {!!p.live && <Badge tone="ok">Live v{p.live}</Badge>}
              <Standing p={p} under={label} />
              {p.waits && p.state === "returned" && <Badge tone="warn">Sent back to you</Badge>}
              {isUnsaved(me?.email, p.id) && <Badge tone="warn">Unsaved changes</Badge>}
              {p.reports > 0 && <Badge tone="warn"><Flag aria-hidden /> {plural(p.reports, "report")}</Badge>}
              {p.sourceId > 0 && <Badge tone="info"><GitBranch aria-hidden /> Linked</Badge>}
            </div>
            <div className="mt-auto border-t border-line pt-2.5">{d?.by ? <FaceOf p={d.by} line={`Saved ${minute(p.savedAt)}${p.savedByKey ? " with an API key" : ""}`} /> : <span className="text-small text-muted">Saved by {nameOf(p.savedBy)}, {minute(p.savedAt)}</span>}</div>
          </div>
        </Link>
      </li>
    })}
  </ul>
}
