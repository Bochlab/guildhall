import { BookOpen, CircleCheck, Hourglass, Network, Swords } from "lucide-react"
import type { ReactNode } from "react"
import { Link } from "react-router"
import { api } from "@/api/client"
import type { Me, ReadyItem, ReadyMade, ReadyPublish } from "@/api/types"
import { Badge, Button, Note, PageHeader, ReadState } from "@/components/ui"
import { projectPath } from "@/lib/forge"
import { useMe } from "@/shared/me"
import { useForgeAct } from "./act"
import { useReady } from "./Offer"
import { Replaces } from "./Code"

// The Courses and Range designs that come with Guildhall: which can be published now, and what the others wait for.

const KIND: Record<string, string> = { course: "Course", ctf: "CTF", exam: "Exam", design: "Range design" }
const ICON = { ctf: Swords, design: Network }

function Row({ x }: { x: ReadyItem }) {
  const Icon = ICON[x.kind as keyof typeof ICON] ?? BookOpen
  return (
    <li className="way flex-nowrap!">
      <span className="ic"><Icon aria-hidden /></span>
      <div className="min-w-0 flex-1">
        <b className="block">{x.title}</b>
        <span className="block text-small text-muted">{KIND[x.kind]} · {x.description}</span>
        {x.why && <span className="block text-small text-gold [overflow-wrap:anywhere]">{x.why}{x.projectId > 0 && <> <Link to={projectPath(x.projectId)} className="underline">Open its project</Link></>}</span>}
      </div>
      {x.state === "published" && <Badge tone="ok"><CircleCheck aria-hidden /> Published</Badge>}
      {x.state === "busy" && <Badge tone="warn"><Hourglass aria-hidden /> Goes live soon</Badge>}
    </li>
  )
}

function Group({ title, line, of, children }: { title: string; line?: ReactNode; of: ReadyItem[]; children?: ReactNode }) {
  if (!of.length) return null
  return (
    <section className="mb-5" aria-label={title}>
      <h2 className="section-title mb-1.5">{title}</h2>
      {line && <p className="mb-2.5 text-small text-muted">{line}</p>}
      <ul className="rows" aria-label={title}>{of.map((x) => <Row key={x.kind + x.slug} x={x} />)}</ul>
      {children}
    </section>
  )
}

/** What there is, in groups by what can be done with it. wide: the button takes the whole width, as in setup. */
export function Ready({ me, wide }: { me: Me; wide?: boolean }) {
  const ready = useReady()
  const publish = useForgeAct((digest: string) => api<ReadyMade>("/api/forge/ready", { digest } satisfies ReadyPublish))
  const build = useForgeAct(() => api<ReadyMade>("/api/forge/ready/templates", {}))
  const d = ready.data
  const on = (...states: string[]) => d?.items.filter((x) => states.includes(x.state)) ?? []
  const now = on("ready")
  const large = wide ? "h-11 w-full" : ""
  const courses = now.some((x) => x.kind !== "design")
  const unbuilt = d?.templates.filter((t) => t.state !== "building") ?? []
  const some = d && now.length < d.items.length - on("other").length
  return (
    <>
      <ReadState query={ready} what="the ready-made content" />
      {publish.isError && <Note tone="bad" role="alert" className="mb-4">{publish.error.message}</Note>}
      <div role="status">{publish.isSuccess && now.length === 0 && <Note tone="ok" className="mb-4">Published. Everyone who signs in can start the Courses now.</Note>}</div>
      <Group title="Ready to publish" of={now} line={<>{d?.ludus === "none" ? "Needs no Ludus server." : "Tested with this version of Guildhall."}{courses && " Everyone who signs in can start the Courses."}</>}>
        {!!d?.code.length && (
          <div className="mt-3 text-small text-muted">This also puts onto your Ludus server:
            <ul className="mt-1 list-disc pl-5 [overflow-wrap:anywhere]">{d.code.map((c) => <li key={c}>{c}</li>)}</ul>
          </div>
        )}
        <Replaces of={d?.replaces ?? []} />
        {me.isAdmin ? <Button className={`mt-3 ${large}`} disabled={publish.isPending} onClick={() => publish.mutate(d!.digest)}>{publish.isPending ? "Publishing..." : now.length === 1 ? `Publish ${now[0].title}` : some ? `Publish these ${now.length}` : `Publish all ${now.length}`}</Button>
          : <p className="mt-3 text-small">An Admin publishes these.</p>}
      </Group>
      <Group title="Needs Ludus" of={on("ludus")} line={d?.ludus === "down" ? `Ludus does not answer: ${d.problem}` : me.isAdmin ? <>Come back here once <Link to={wide ? "/setup/ludus" : "/admin/ludus"} className="text-accent underline">Ludus is connected</Link>.</> : "An Admin connects Ludus first."} />
      {on("template").length > 0 && (
        <Group title="Waits for a template" of={on("template")} line="A template is what Ludus makes the VMs from. Building one takes about an hour.">
          <Note tone={unbuilt.length ? "warn" : "info"} className="mt-3">
            <ul className="grid gap-1">
              {d!.templates.map((t) => <li key={t.name}><span className="font-mono text-small [overflow-wrap:anywhere]">{t.name}</span>: {t.state === "building" ? "Ludus is building it now." : t.state === "unbuilt" ? "not built yet." : "Ludus does not have it. Add it there first."}</li>)}
            </ul>
            {me.isAdmin && d!.templates.some((t) => t.state === "unbuilt") && <Button variant="normal" size="sm" className="mt-2" disabled={build.isPending} onClick={() => build.mutate(undefined)}>{build.isPending ? "Starting..." : "Build now"}</Button>}
          </Note>
          {build.isError && <Note tone="bad" role="alert" className="mt-3">{build.error.message}</Note>}
        </Group>
      )}
      <Group title="Waits for its Range design" of={on("design")} line="Publish these once it is live. This page follows it." />
      <Group title="Published" of={on("published", "busy")} />
      <Group title="Yours is another one" of={on("other")} line="The Forge has something of its own under these names, and that stays as it is." />
    </>
  )
}

/** In the Library, for as long as Guildhall is there. */
export function ReadyPage() {
  const me = useMe()
  return (
    <>
      <PageHeader title="Library" line="Courses and Range designs that come with this version of Guildhall." />
      {me && <div className="max-w-3xl"><Ready me={me} /></div>}
    </>
  )
}
