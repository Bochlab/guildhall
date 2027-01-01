import { useMutation, useQueryClient } from "@tanstack/react-query"
import { useState } from "react"
import { api } from "@/api/client"
import type { Key, KeyCreate } from "@/api/types"
import { CopyButton } from "@/components/more"
import { Button, Input, Label, Note } from "@/components/ui"

// Making an API key, on the Profile and on the Forge's Home.

/** Makes a key from what KeyFields hold. */
export function useMakeKey() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (v: Record<string, unknown>) => api<Key>("/api/me/keys", { name: String(v.name).trim(), days: Number(v.days), opens: String(v.opens ?? "forge") } satisfies KeyCreate),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["keys"] }),
  })
}

/** What a key can be for, by the role that may make it. */
export const OPENS: Record<string, { name: string; can: string }> = {
  forge: { name: "Making content", can: "It reads and changes drafts, makes a release and starts a Test run on real machines. It can never approve or publish." },
  "org-look": { name: "Looking at my Organization", can: "It reads what everybody in it does: the teams, who is where, and who has which qualification. It changes nothing." },
  org: { name: "Reading my Organizations", can: "It reads the people, teams and qualifications of the Organizations you own, and changes nothing. Good for a dashboard or a report." },
  "org-edit": { name: "Reading and changing my Organizations", can: "It also makes teams and qualifications and puts people in them, in your name. It invites nobody, names no Owner or trainer and answers no request." },
  settings: { name: "Guildhall's settings", can: "It reads the settings, and changes whether participants are shown who watches their screen. It changes no limit and nobody's rights." },
}

/** Whom the key is for is a choice where the person may make several kinds. */
export function KeyFor({ kinds }: { kinds: string[] }) {
  const [on, setOn] = useState(kinds[0])
  return (
    <div className="w-full">
      <Label htmlFor="key-opens" className="mb-1.5 text-small font-semibold">What it is for</Label>
      <select id="key-opens" name="opens" className="input sm:max-w-md" value={on} onChange={(e) => setOn(e.target.value)} aria-describedby="key-can">
        {kinds.map((k) => <option key={k} value={k}>{OPENS[k].name}</option>)}
      </select>
      <p id="key-can" className="mt-1 text-small text-muted">{OPENS[on].can}</p>
    </div>
  )
}

export function KeyFields({ name }: { name?: string }) {
  return (
    <>
      <div className="min-w-[min(100%,9rem)] flex-1">
        <Label htmlFor="key-name" className="mb-1.5 text-small font-semibold">Key name</Label>
        <Input id="key-name" name="name" required maxLength={60} autoComplete="off" defaultValue={name} />
      </div>
      <div className="w-36">
        <Label htmlFor="key-days" className="mb-1.5 text-small font-semibold">Expires in (days)</Label>
        <Input id="key-days" name="days" type="number" required min={1} max={365} defaultValue={90} />
      </div>
    </>
  )
}

/** The key, this one time. */
export function MadeKey({ made, onHide }: { made: Key; onHide?: () => void }) {
  return (
    <Note tone="ok" role="status">
      <p><b>{made.name} works now.</b> Copy the key: it is not shown again.</p>
      <code className="my-1.5 block font-mono text-small text-ink [overflow-wrap:anywhere]">{made.key}</code>
      <div className="flex flex-wrap gap-2"><CopyButton text={made.key!} label="Copy key" />{onHide && <Button type="button" size="sm" variant="plain" onClick={onHide}>Done, hide it</Button>}</div>
    </Note>
  )
}
