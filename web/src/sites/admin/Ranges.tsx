import { useSearchParams } from "react-router"
import { EmptyState, Note, PageHeader } from "@/components/ui"
import { Outside, RangeList } from "@/shared/Ranges"
import type { Range } from "@/api/types"
import { useLive } from "@/shared/live"

/** Everyone's Ranges, with what an Admin may do to them, and those made outside Guildhall. */
export function Ranges() {
  const list = useLive<Range[]>(["ranges"], "/api/ranges")
  const [params, setParams] = useSearchParams()
  return (
    <>
      <PageHeader title="Everyone's Ranges" line="Every Range on the Ludus server and whose it is." />
      {list.isError && <Note tone="bad" role="alert" className="mb-4">{list.error.message}</Note>}
      {list.data?.length === 0 && <EmptyState small title="Nobody has a Range" />}
      {!!list.data?.length && <RangeList list={list.data} label="Everyone's Ranges" everyone at={params.get("range")} onPick={(r) => setParams({ range: String(r.id) })} />}
      <Outside all />
    </>
  )
}
