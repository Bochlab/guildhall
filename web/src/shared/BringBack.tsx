import { useMutation, useQueryClient } from "@tanstack/react-query"
import { ArchiveRestore } from "lucide-react"
import { useState } from "react"
import { api, ApiError } from "@/api/client"
import type { HostCode } from "@/api/types"
import { Button, Note } from "@/components/ui"
import { ConfirmWindow } from "@/components/Window"

type Version = { id: number; status: string; wasLive: boolean }

/** The last release people got, when staff retired it: the one Bring back is for. */
const canComeBack = (v: Version, all: Version[]) => v.status === "retired" && !all.some((o) => o.wasLive && o.id > v.id)

/** Makes a retired release live again, as it was approved. */
export function BringBack({ v, versions, kind, name }: { v: Version; versions: Version[]; kind: "courses" | "blueprints"; name: string }) {
  const qc = useQueryClient()
  const [asking, setAsking] = useState(false)
  const back = useMutation({
    mutationFn: (digest: string) => api(`/api/${kind}/${v.id}/bring-back`, { digest }),
    onSuccess: () => setAsking(false),
    onSettled: () => qc.invalidateQueries(),
  })
  if (!canComeBack(v, versions)) return null
  // Ludus no longer holds all of its code: an Admin sees what goes onto the host again, and confirms it.
  const code = back.error instanceof ApiError && back.error.code === "host_code" ? back.error.body as HostCode : null
  return (
    <>
      <Button variant="normal" onClick={() => { back.reset(); setAsking(true) }}><ArchiveRestore aria-hidden /> Bring back</Button>
      {asking && (
        <ConfirmWindow title={`Bring back ${name}?`} action={back.isPending ? "Bringing it back..." : code ? "Install and bring back" : "Bring back"} busy={back.isPending} onConfirm={() => back.mutate(code?.digest ?? "")} onCancel={() => setAsking(false)}>
          People can {kind === "courses" ? "start" : "launch"} it again. It is the release that was approved, so nobody reviews it anew.
          {code && (
            <div role="alert" className="mt-2">
              <p>Ludus no longer holds all that it runs. This installs code on the Ludus host again, as it was approved, with the Proxmox credentials in reach:</p>
              <ul className="mt-1 list-disc pl-5">{code.installs.map((x) => <li key={x} className="[overflow-wrap:anywhere]">{x}</li>)}</ul>
            </div>
          )}
          {back.isError && !code && <p role="alert" className="mt-2 text-danger">{back.error.message}</p>}
        </ConfirmWindow>
      )}
    </>
  )
}

/** What a version is that a newer release replaced. */
export const ReplacedNote = ({ v }: { v: Version }) => v.status === "replaced" && (
  <Note tone="info" className="mb-3">
    {v.wasLive ? "A newer release took this one's place. Who started it, or has it from an Assignment, goes on with it." : "A newer release replaced this one before it was published."} It is kept as it was, to read only.
  </Note>
)
