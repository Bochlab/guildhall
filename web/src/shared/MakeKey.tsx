import { useMutation, useQueryClient } from "@tanstack/react-query"
import { api } from "@/api/client"
import type { Key, KeyCreate } from "@/api/types"
import { CopyButton } from "@/components/more"
import { Button, Input, Label, Note } from "@/components/ui"

// Making an API key, on the Profile and on the Forge's Home.

/** Makes a key from what KeyFields hold. */
export function useMakeKey() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (v: Record<string, unknown>) => api<Key>("/api/me/keys", { name: String(v.name).trim(), days: Number(v.days) } satisfies KeyCreate),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["keys"] }),
  })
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
