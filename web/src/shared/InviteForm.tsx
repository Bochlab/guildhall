import type { Invite } from "@/api/types"
import { useQueryClient, useMutation } from "@tanstack/react-query"
import { api } from "@/api/client"
import { useId, type FormEvent } from "react"
import { Button, CopyButton, Input, Label, Note } from "@/components/ui"
import { until } from "@/lib/format"

export function InviteForm({ onClose }: { onClose: () => void }) {
  const qc = useQueryClient()
  const invite = useMutation({
    mutationFn: (email: string) => api<Invite>("/api/invites", { email }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["people"] }),
  })
  const submit = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault()
    invite.mutate(String(new FormData(e.currentTarget).get("email")))
  }
  return (
    <section className="panel mb-4.5 max-w-xl" aria-labelledby="invite-title">
      <h2 id="invite-title" className="section-title mb-1">Invite a person</h2>
      <p className="mb-3 text-small text-muted">Guildhall sends no email: copy the link and hand it over yourself. It works once.</p>
      <form onSubmit={submit} className="flex flex-wrap items-end gap-2">
        <div className="min-w-[min(100%,14rem)] flex-1">
          <Label htmlFor="invite-email" className="mb-1.5 text-small font-semibold">Email</Label>
          <Input id="invite-email" name="email" type="email" required autoComplete="off" />
        </div>
        <Button type="submit" disabled={invite.isPending}>Make link</Button>
        <Button type="button" variant="plain" onClick={onClose}>Close</Button>
      </form>
      {invite.isError && <Note tone="bad" role="alert" className="mt-2">{invite.error.message}</Note>}
      {invite.data && <LinkToCopy what="Invite link" link={invite.data} />}
    </section>
  )
}

/** A link that opens an account, for whoever made it to hand over. */
export function LinkToCopy({ what, link }: { what: string; link: Invite }) {
  const id = useId()
  return (
    <div className="mt-3">
      <Label htmlFor={id} className="mb-1.5 text-small font-semibold">{what} for {link.email}, until {until(link.expiresAt)}</Label>
      <div className="flex gap-2">
        <Input id={id} readOnly autoFocus value={link.url} onFocus={(e) => e.currentTarget.select()} className="font-mono" />
        <CopyButton text={link.url} className="h-8" />
      </div>
    </div>
  )
}
