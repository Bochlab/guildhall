import { Package } from "lucide-react"
import { api } from "@/api/client"
import type { Imported } from "@/api/types"
import { Button, Note } from "@/components/ui"
import { useForgeAct } from "./act"
import { Brought } from "./Rows"

/** Offers the starter content while the Forge is empty, then says what it brought. */
export function Starter({ empty }: { empty: boolean }) {
  const add = useForgeAct(() => api<Imported[]>("/api/forge/starter", {}))
  return (
    <>
      {empty && !add.isSuccess && (
        <section className="way mb-4 rounded-md" aria-labelledby="starter-title">
          <span className="ic"><Package aria-hidden /></span>
          <div className="min-w-[min(100%,12rem)] flex-1">
            <h2 id="starter-title" className="font-display text-body font-semibold">Try two Courses and two Range designs</h2>
            <p className="text-small text-muted">Preview File permissions without Ludus. These offline drafts stay in the Forge until you publish them.</p>
          </div>
          <Button type="button" variant="normal" disabled={add.isPending} onClick={() => add.mutate(undefined)}>{add.isPending ? "Adding..." : "Add starter content"}</Button>
        </section>
      )}
      {add.isError && <Note tone="bad" role="alert" className="mb-4">{add.error.message}</Note>}
      <div role="status">{add.data && <Brought from="The starter content" list={add.data}>Open File permissions and choose Preview to try the lesson and quiz. For Linux first steps, publish Kali desktop first.</Brought>}</div>
    </>
  )
}
