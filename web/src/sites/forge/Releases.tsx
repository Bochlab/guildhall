import { useQuery } from "@tanstack/react-query"
import { api } from "@/api/client"
import type { Forge } from "@/api/types"
import { EmptyState, Loading, PageHeader, ReadError } from "@/components/ui"
import { releaseStep, unfinished } from "@/lib/forge"
import { ProjectSection } from "./Rows"

/** Every release that is not finished: what waits for the reader first, then what others have in hand. */
export function Releases() {
  const forge = useQuery({ queryKey: ["forge"], queryFn: () => api<Forge>("/api/forge") })
  const all = (forge.data?.projects ?? []).filter(unfinished)
  const waits = all.filter((p) => p.waits)
  const others = all.filter((p) => !p.waits)
  return (
    <>
      <PageHeader title="Releases" line="What is on its way to people: tested, reviewed by a second person, then live." />
      {forge.isError && <ReadError what="The releases" error={forge.error} onRetry={() => forge.refetch()} retrying={forge.isFetching} stale={!!forge.data} className="mb-4" />}
      {forge.isPending && <Loading what="the releases" />}
      {forge.data && all.length === 0 && (
        <EmptyState art="/art/empty-deps.png" title="No release is on its way">A project's page makes one from its newest revision. What is live already is in the Library.</EmptyState>
      )}
      <div className="grid grid-cols-[minmax(0,1fr)] gap-6">
        {waits.length > 0 && <ProjectSection title="Waiting for you" of={waits} step={releaseStep} />}
        {others.length > 0 && <ProjectSection title="On their way" of={others} step={releaseStep} />}
      </div>
    </>
  )
}
