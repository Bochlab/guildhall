import { useQuery } from "@tanstack/react-query"
import { Bot, Plus } from "lucide-react"
import { lazy, Suspense, useState } from "react"
import { Link } from "react-router"
import { api } from "@/api/client"
import type { Forge, Project } from "@/api/types"
import { Button, EmptyState, Loading, PageHeader, ReadError } from "@/components/ui"
import { ProjectSection } from "./Rows"
import { isUnsaved } from "@/lib/unsaved"
import { useMe } from "@/shared/me"

const ReadyOffer = lazy(() => import("./Offer").then((m) => ({ default: m.ReadyOffer })))
const AgentWindow = lazy(() => import("./Agent"))

const SHOWN = 5

/** The Forge: the releases that wait for the person, and what else they worked on last. */
export function Home() {
  const [helping, setHelping] = useState(false)
  const me = useMe()
  const forge = useQuery({ queryKey: ["forge"], queryFn: () => api<Forge>("/api/forge") })
  const all = forge.data?.projects ?? []
  const waits = all.filter((p) => p.waits)
  const kept = (p: Project) => Number(isUnsaved(me?.email, p.id)) // first, so that nobody forgets it
  const mine = all.filter((p) => !p.waits && (p.savedBy === me?.email || kept(p))).sort((a, b) => kept(b) - kept(a) || b.savedAt.localeCompare(a.savedAt)).slice(0, SHOWN)
  return (
    <>
      <PageHeader title="The Forge" line="Create Courses and the Ranges they use. Test and publish here, then assign in Teach.">
        <Button asChild variant="normal"><Link to="/forge/library/ready">Ready-made</Link></Button>
        <Button asChild variant="normal"><Link to="/forge/ranges">Range designs</Link></Button>
        <Button asChild variant="normal"><Link to="/forge/projects?new=1"><Plus aria-hidden /> New Course</Link></Button>
      </PageHeader>
      {forge.isError && <ReadError what="The Forge" error={forge.error} onRetry={() => forge.refetch()} retrying={forge.isFetching} stale={!!forge.data} className="mb-4" />}
      {forge.isPending && <Loading what="the projects" />}
      {me && <Suspense><ReadyOffer me={me} /></Suspense>}
      {forge.data && (
        <div className="grid grid-cols-[minmax(0,1fr)] items-start gap-4.5 xl:grid-cols-2">
          <div className="grid min-w-0 gap-4.5">
            <ProjectSection title="Waiting for you" of={waits}
              none={<EmptyState small title="Nothing waits for you">What others send you to review shows here, and what was sent back to you.</EmptyState>} />
            <section className="way rounded-md" aria-labelledby="agent-title">
              <span className="ic"><Bot aria-hidden /></span>
              <div className="min-w-[min(100%,12rem)] flex-1">
                <h2 id="agent-title" className="font-display text-body font-semibold">Let an AI agent help</h2>
                <p className="text-small text-muted">With a key of yours it can change drafts, make a release and start a Test run on real machines. Only people approve and publish. <Link to="/profile#keys" className="text-accent underline">Your API keys</Link></p>
              </div>
              <Button type="button" variant="normal" onClick={() => setHelping(true)}>Set it up</Button>
            </section>
          </div>
          <ProjectSection title="You worked on" of={mine}
            none={<EmptyState small title={waits.length ? "Nothing else yet" : "Nothing yet"} action={<Button asChild variant="normal" size="sm"><Link to="/forge/projects">Open Courses</Link></Button>}>What you save here shows up, the newest first.</EmptyState>} />
        </div>
      )}
      {helping && <Suspense><AgentWindow onClose={() => setHelping(false)} /></Suspense>}
    </>
  )
}