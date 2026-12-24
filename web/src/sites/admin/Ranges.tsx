import { useSearchParams } from "react-router"
import type { Range, RangesPage } from "@/api/types"
import { EmptyState, Note, PageHeader, ReadState } from "@/components/ui"
import { ApiError } from "@/api/client"
import { Listing, PAGE, paged, ShowMore } from "@/shared/Listing"
import { useLive } from "@/shared/live"
import { usePage } from "@/shared/page"
import { Outside, RangeList } from "@/shared/Ranges"

/** Everyone's Ranges, with what an Admin may do to them, and those made outside Guildhall. */
export function Ranges() {
  const l = usePage<Range, RangesPage>("ranges", "/api/ranges/page", { of: (a) => a.ranges })
  const [params, setParams] = useSearchParams()
  const at = params.get("range")
  const items = l.data?.items ?? []
  // The Range an address names may be further down than the list shows.
  const far = useLive<Range>(["ranges", at], `/api/ranges/${encodeURIComponent(at ?? "")}`, { enabled: at !== null && !!l.data && !items.some((r) => String(r.id) === at) })
  const gone = far.error instanceof ApiError && far.error.status === 404
  return (
    <>
      <PageHeader title="Everyone's Ranges" line="Every Range on the Ludus server and whose it is." />
      {gone && <Note tone="info" role="status" className="mb-4">The Range this page was opened for is gone.</Note>}
      <Listing what="Ranges" {...paged(l)} onMore={undefined} empty={<EmptyState small title="Nobody has a Range" />}>
        <RangeList stale={l.list.isError && <ReadState query={l.list} what="Ranges" />} list={items} label="Everyone's Ranges" everyone at={at} far={gone ? undefined : far.data}
          more={<ShowMore className="mb-5" shown={items.length} total={l.data?.found ?? 0} step={PAGE} busy={l.list.isFetching} onMore={l.more} />} onPick={(r) => setParams({ range: String(r.id) })} />
      </Listing>
      <Outside all />
    </>
  )
}
