import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { useEffect, useRef } from "react"
import { Link, Navigate, useLocation, useNavigate, useSearchParams } from "react-router"
import { api } from "@/api/client"
import type { Blueprint, LaunchRequest, Range, Status } from "@/api/types"
import { RankFilter } from "@/components/more"
import { Button, EmptyState, Note, PageHeader, RankGem, ReadState } from "@/components/ui"
import { Window } from "@/components/Window"
import { filterByRank, RANKS } from "@/lib/blueprintFilter"
import { mayEnter } from "@/lib/sites"
import { BlueprintArt, CARDS } from "@/shared/Art"
import { BlueprintCard } from "@/shared/Design"
import { LaunchPreview } from "@/shared/Launch"
import { FilterLine } from "@/shared/Listing"
import { LudusAway, Outside, RangeList } from "@/shared/Ranges"
import { useLive } from "@/shared/live"
import { useKept } from "@/shared/place"
import { useMe } from "@/shared/me"

/** The person's own Ranges and every way into them, then what they may launch. */
export function Ranges() {
  const me = useMe()
  const list = useLive<Range[]>(["ranges"], "/api/ranges")
  const status = useQuery({ queryKey: ["status"], queryFn: () => api<Status>("/api/status") }).data
  const usage = status?.usage
  const [params, setParams] = useSearchParams()
  const at = params.get("range")
  const mine = list.data ?? []
  // A link may lead an Admin here to another person's Range, and those have a page of their own.
  const other = useQuery({ queryKey: ["ranges", at], queryFn: () => api<Range>(`/api/ranges/${encodeURIComponent(at ?? "")}`), enabled: !!me?.isAdmin && at !== null && list.isSuccess && !mine.some((r) => String(r.id) === at) }).data
  if (me && other && other.owner !== me.email) return <Navigate to={`/admin/ludus/ranges?range=${at}`} replace />

  return (
    <>
      <PageHeader title="Ranges" line={usage?.rangeLimit ? `You hold ${usage.rangesUsed} of the ${usage.rangeLimit} Ranges you may have at once.` : "The Ranges you hold, how to reach them, and what you can launch."} />
      <ReadState query={list} what="Ranges" stale={mine.length > 0} />
      {mine.length > 0
        ? <RangeList stale={list.isError && <ReadState query={list} what="Ranges" />} list={mine} label="Your Ranges" at={at} onPick={(r) => setParams({ range: String(r.id) })} />
        : list.isSuccess && <><LudusAway status={status} /><EmptyState small title="No Ranges running">Pick one below to launch it, or open a Range Unit of a Course.</EmptyState></>}
      <Outside />
      <LaunchList staff={mayEnter(me, "teach")} usage={usage} />
    </>
  )
}

/** What the person may launch by itself, outside a Course. A card opens its launch preview, which ?launch= names. */
function LaunchList({ staff, usage }: { staff: boolean; usage?: Status["usage"] }) {
  const list = useQuery({ queryKey: ["designs"], queryFn: () => api<Blueprint[]>("/api/designs") })
  const [params, setParams] = useSearchParams()
  const { hash } = useLocation()
  const [rank, setRank] = useKept("rank", "all")
  const [search, setSearch] = useKept("search", "")
  const all = list.data ?? []
  const shown = filterByRank(all, rank, search)
  const counts = Object.fromEntries(RANKS.map((r) => [r, all.filter((b) => b.rank === r).length]))
  const slug = params.get("launch")
  const open = all.find((b) => b.slug === slug)
  const at = useRef<HTMLElement>(null)
  // A link from another page to this list: it is here to go to once the page is drawn.
  useEffect(() => { if (hash === "#launch") at.current?.scrollIntoView() }, [hash, list.isSuccess])
  const show = (b?: Blueprint) => setParams((p) => { p.delete("launch"); if (b) p.set("launch", b.slug); return p }, { replace: !b, preventScrollReset: true })
  return (
    <section id="launch" ref={at} aria-labelledby="launch-list-title" className="mt-8 scroll-mt-16">
      <h2 id="launch-list-title" className="section-title mb-3">Launch a Range</h2>
      <ReadState query={list} what="Range designs" stale={all.length > 0} />
      {slug && list.isSuccess && !open && <Note tone="warn" role="alert" className="mb-4">You cannot launch {slug}: it is not published, or not for you.</Note>}
      {list.isSuccess && all.length === 0 ? (
        <EmptyState art="/art/empty-ranges.png" title="Nothing to launch yet"
          action={staff && <Button asChild><Link to="/teach/designs">Open Range designs in Teach</Link></Button>}>
          {staff
            ? "Only what is published shows up here. An Author makes a Range design in the Forge, and someone else approves its release with a Rank."
            : "Nothing is published yet. Ask an Instructor or an Admin."}
        </EmptyState>
      ) : all.length > 0 && (
        <>
          <FilterLine what="what you can launch" total={all.length} shown={shown.length} value={search} onChange={setSearch}>
            <RankFilter ranks={RANKS} counts={counts} total={all.length} value={rank} onChange={setRank} />
          </FilterLine>
          {shown.length === 0 && (
            <EmptyState small title="Nothing matches this filter"
              action={<Button variant="normal" size="sm" onClick={() => { setRank("all"); setSearch("") }}>Clear filters</Button>} />
          )}
          {shown.length > 0 && (
            <ul className={CARDS} aria-label="What you can launch">
              {shown.map((b) => <BlueprintCard key={b.id} b={b} open={open?.id === b.id} onOpen={() => show(b)} />)}
            </ul>
          )}
        </>
      )}
      {open && (
        <Window side title={<span className="flex items-center gap-2"><RankGem rank={open.rank} decorative />{open.name}</span>} line="Its network, what it uses, and your Workstation."
          before={<BlueprintArt b={open} className="-mx-4.5 -mt-4.5 mb-3.5" />} onClose={() => show()}>
          <div className="mt-3">
            <ReadState query={list} what="Range designs" />
            <LaunchDrawer key={open.id} b={open} usage={usage} stale={list.isError} />
          </div>
        </Window>
      )}
    </section>
  )
}

function LaunchDrawer({ b, usage, stale }: { b: Blueprint; usage?: Status["usage"]; stale: boolean }) {
  const navigate = useNavigate()
  const qc = useQueryClient()
  const launch = useMutation({
    mutationFn: (workstation: string) => api<Range>("/api/ranges", { blueprintId: b.id, workstation } satisfies LaunchRequest),
    onSuccess: async (r) => {
      qc.invalidateQueries({ queryKey: ["status"] })
      await qc.invalidateQueries({ queryKey: ["ranges"] })
      navigate(`/ranges?range=${r.id}`)
      window.scrollTo(0, 0)
    },
  })
  return <LaunchPreview b={b} usage={usage} stale={stale} blocked={stale ? "Read the Range designs again before launching." : b.blocked} choose drawer launch={(w, done) => launch.mutate(w, { onSettled: done })} busy={launch.isPending} error={launch.error} />
}
