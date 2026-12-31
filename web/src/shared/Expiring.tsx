import { useMutation, useQueryClient } from "@tanstack/react-query"
import { Link } from "react-router"
import { api } from "@/api/client"
import type { Range } from "@/api/types"
import { Button } from "@/components/ui"
import { until } from "@/lib/format"

export function Expiring({ range, extend }: { range: Range; extend: boolean }) {
  const client = useQueryClient()
  const change = useMutation({
    mutationFn: () => api<Range>(`/api/ranges/${range.id}/extend`, {}),
    onSuccess: () => client.invalidateQueries({ queryKey: ["ranges"] }),
  })
  return <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
    <span className="min-w-0 flex-1 basis-64 [overflow-wrap:anywhere]">
      <b>Range {range.number || range.id}</b> · {range.blueprint} ends within the hour and Guildhall then destroys it. {range.endsAt && until(range.endsAt)}
    </span>
    <Link to={`/ranges?range=${range.id}`} className="font-semibold underline">Open Ranges<span className="sr-only"> · Range {range.number || range.id}</span></Link>
    {extend && <Button variant="normal" size="sm" onClick={() => change.mutate()} disabled={change.isPending}>
      Extend<span className="sr-only"> Range {range.number || range.id}</span>
    </Button>}
    {change.isError && <p className="w-full">{change.error.message}</p>}
  </div>
}
