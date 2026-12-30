import { useMutation, useQueryClient } from "@tanstack/react-query"
import { Plus } from "lucide-react"
import { useState } from "react"
import { Link, useSearchParams } from "react-router"
import { api } from "@/api/client"
import type { GalaxyRequest, GalaxyReview } from "@/api/types"
import { Button, Input, Label, Note } from "@/components/ui"
import { ConfirmWindow, FormWindow, Window } from "@/components/Window"

export function Galaxy({ current }: { current: boolean }) {
  const [params] = useSearchParams()
  const add = params.get("add")
  const [open, setOpen] = useState(add === "role" || add === "collection")
  return <>
    <Button disabled={!current} aria-haspopup="dialog" onClick={() => setOpen(true)}><Plus aria-hidden />Add role or collection</Button>
    {open && <Add current={current} close={() => setOpen(false)} />}
  </>
}

function Add({ current, close }: { current: boolean; close: () => void }) {
  const qc = useQueryClient()
  const [params] = useSearchParams()
  const add = params.get("add")
  const [item, setItem] = useState<GalaxyRequest>({ kind: add === "collection" ? "collection" : "role",
    name: add ? params.get("q") ?? "" : "", version: add ? params.get("version") ?? "" : "", approval: "" })
  const review = useMutation({ mutationFn: (req: GalaxyRequest) => api<GalaxyReview>("/api/ludus/galaxy/review", req) })
  const install = useMutation({
    mutationFn: (approval: string) => api<{ version: string }>("/api/ludus/galaxy/install", { ...item, approval }),
    onSettled: () => {
      for (const key of ["range-library", "library-offers", "dependencies", "galaxy-pins", "ludus-sources", "audit"]) qc.invalidateQueries({ queryKey: [key] })
    },
  })
  const r = review.data
  const role = item.kind === "role"
  if (install.data) return <Window title="Installation verified" onClose={close}>
    <p className="font-semibold [overflow-wrap:anywhere]">{item.name}</p>
    <Note className="my-3" tone="ok">Global version {install.data.version} reported by Ludus.</Note>
    <p>Open or create a Range design in the Forge. Choose a VM and find Add configuration. {role
      ? "Choose Add a role to apply this role to the VM."
      : "Choose Add a collection to pin it for the whole design. A collection supplies plugins and roles. It does not run as a role."}</p>
    <div className="mt-4 flex flex-wrap justify-end gap-2">
      <Button variant="plain" onClick={close}>Close</Button>
      <Button asChild><Link to="/forge/ranges">Use in a Range</Link></Button>
    </div>
  </Window>
  if (!r) return <FormWindow title="Add role or collection" line="Choose a release on Ansible Galaxy. A role configures a VM. A collection provides roles and plugins."
    busy={review.isPending} error={review.error} onCancel={close} action={review.isPending ? "Checking release..." : "Review release"}
    onSubmit={({ kind, name, version }) => {
      const req = { kind, name: name.trim(), version: version.trim(), approval: "" }
      setItem(req)
      review.mutate(req)
    }}>
    <fieldset disabled={review.isPending} className="mt-4 grid gap-2">
      <Label htmlFor="galaxy-kind">Kind</Label>
      <select id="galaxy-kind" className="input" name="kind" defaultValue={item.kind}><option value="role">Role</option><option value="collection">Collection</option></select>
      <Label htmlFor="galaxy-name">Full name</Label>
      <Input id="galaxy-name" name="name" required maxLength={128} defaultValue={item.name} placeholder="namespace.name" autoComplete="off" />
      <Label htmlFor="galaxy-version">Version</Label>
      <Input id="galaxy-version" name="version" required maxLength={64} defaultValue={item.version} placeholder="1.2.3" autoComplete="off" />
      <a className="text-small text-accent underline" href="https://galaxy.ansible.com/" target="_blank" rel="noreferrer">Find names and versions on Ansible Galaxy</a>
    </fieldset>
  </FormWindow>
  const blocked = !!r.blocked || !current || install.isError
  return <ConfirmWindow title={"Review Galaxy " + item.kind} safeFirst tone="primary" busy={install.isPending}
    action={blocked ? undefined : install.isPending ? "Installing..." : "Approve and install"}
    onCancel={close} onConfirm={() => install.mutate(r.approval)}
    extra={blocked && current && <Button className="mt-3" variant="normal" onClick={() => { install.reset(); review.reset() }}>Review another release</Button>}>
    <div className="grid gap-2 text-small [overflow-wrap:anywhere]">
      <b className="text-ink">{item.name} · {item.version}</b>
      <a className="text-accent underline" href={r.origin} target="_blank" rel="noreferrer">Review files on {role ? "GitHub" : "Ansible Galaxy"} ↗</a>
      <p>{r.dependencies.length ? "Requires " + r.dependencies.join(", ") : "No dependencies declared."}</p>
      <p>{r.designs.length ? "Used by " + r.designs.join(", ") : "No Range designs use this name."}</p>
      <p>{role ? "Git tags can move. Guildhall checks the upload again and includes the version in its receipt." : "Guildhall checks the Galaxy digest again. Ludus downloads the pinned collection."}</p>
      <details><summary className="cursor-pointer text-accent">SHA-256 of the {role ? "upload" : "release"}</summary><code>{r.digest}</code></details>
      {r.blocked ? <Note tone="warn">{r.blocked}</Note> : <Note tone="warn">Install globally on Ludus. This code can access host credentials when it runs. Approve only after reading it. Personal copies take precedence.</Note>}
      {!current && <p role="alert">The inventory is stale. Refresh it before reviewing again.</p>}
      {install.isError && <p role="alert" className="text-danger">{install.error.message}</p>}
    </div>
  </ConfirmWindow>
}
