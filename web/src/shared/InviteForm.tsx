import type { Class, Invite, Invited, InviteList, InviteRequest } from "@/api/types"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { Download, FileText } from "lucide-react"
import { useEffect, useId, useRef, useState } from "react"
import { api } from "@/api/client"
import { CopyButton } from "@/components/more"
import { Button, Input, Label, Note } from "@/components/ui"
import { people } from "@/lib/course"
import { until } from "@/lib/format"
import { Cell, Table } from "./Listing"

const linksOf = (done: InviteList) => {
  const n = done.people.filter((p) => p.url).length
  return n ? `${n} invite ${n === 1 ? "link" : "links"}` : "Done"
}

/** Whether a checked list needs no look: everybody on it is invited or added, and nobody is left out. */
const clear = (p: InviteList) => !p.wrong.length && p.people.length > 0 && p.people.every((x) => !x.why && !x.renews && (x.link || x.enters || x.joins))

/** Invites one person or a whole class: the list, then what it would do, then the links, which are shown this once.
 * classId: the Class picked at first. org: the Organization or team they are added to, with its Classes; there the links come at
 * once when nobody on the list needs a look. bare: it stands in a window, which has the title. onInvited: who belongs to org now. */
export function InviteForm({ onClose, classId = 0, org, bare, onInvited }: { onClose: () => void; classId?: number; org?: { id: number; name: string; classes: { id: number; name: string }[] }; bare?: boolean; onInvited?: (ids: number[]) => void }) {
  const qc = useQueryClient()
  const classes = useQuery({ queryKey: ["classes"], queryFn: () => api<Class[]>("/api/classes"), enabled: !org })
  const url = org ? `/api/org/${org.id}/invites` : "/api/invites"
  const [list, setList] = useState("")
  const [into, setInto] = useState(classId)
  const [days, setDays] = useState(14)
  const [plan, setPlan] = useState<InviteList>()
  const [unread, setUnread] = useState("")
  const file = useRef<HTMLInputElement>(null)
  const check = useMutation({
    mutationFn: (emails: string) => api<InviteList>(url, { list: emails, classId: into, renew: false, check: true, days } satisfies InviteRequest),
    onSuccess: (p) => { setPlan(p); if (org && clear(p)) invite.mutate({ plan: p, renew: false }) },
  })
  const invite = useMutation({
    // Each person is read again: whoever changed since the list was checked is left alone and shown.
    mutationFn: ({ plan, renew }: { plan: InviteList; renew: boolean }) => api<InviteList>(url, { list: plan.people.map((p) => p.email).join("\n"), classId: into, renew, check: false, days, seen: Object.fromEntries(plan.people.map((p) => [p.email, p.seen])) } satisfies InviteRequest),
    onSuccess: (done) => onInvited?.(done.people.flatMap((p) => (p.id && !p.failed ? [p.id] : []))),
    onSettled: () => ["people", "classes", "class-progress", "assignments", "org", "org-page", "org-people", "org-chart", "accounts", "names", "pickable"].forEach((k) => qc.invalidateQueries({ queryKey: [k] })),
  })
  const mine = org?.classes ?? (classes.data ?? []).filter((c) => c.yours)
  const name = [org?.name, into > 0 && (mine.find((c) => c.id === into)?.name ?? "the Class")].filter(Boolean).join(" and ") || "the Class"
  const again = (emails: string[]) => { invite.reset(); setPlan(undefined); setList(emails.join("\n")); check.mutate(emails.join("\n")) }
  const asks = !!plan && !(org && invite.isPending && clear(plan))
  const step = invite.data ? "links" : asks ? "plan" : "list"
  // Each step takes the place of the one before, and the focus goes with it.
  const top = useRef<HTMLHeadingElement>(null)
  const was = useRef(step)
  useEffect(() => { if (was.current !== step) top.current?.focus(); was.current = step }, [step])
  const title = step === "links" ? linksOf(invite.data!) : step === "plan" ? "Before anyone is invited" : org ? `Invite people to ${org.name}` : "Invite people"
  return (
    <section className={`${bare ? "" : "panel mb-4.5"} ${step === "list" ? "max-w-xl" : "max-w-4xl"}`} aria-labelledby="invite-title">
      <h2 id="invite-title" ref={top} tabIndex={-1} className={bare && step === "list" ? "sr-only" : "section-title mb-1"}>{title}</h2>
      {invite.data ? <Links done={invite.data} name={name} onClose={onClose} onAgain={again} />
        : asks ? <Plan plan={plan} name={name} group={mine.find((c) => c.id === into)?.name} org={org?.name} busy={invite.isPending} error={invite.error?.message}
          onGo={(renew) => invite.mutate({ plan, renew })} onBack={() => { invite.reset(); setPlan(undefined) }} />
        : (
          <form className="grid gap-3" onSubmit={(e) => { e.preventDefault(); check.mutate(list) }}>
            <p className="text-small text-muted">{!bare && "Guildhall sends no email: you get a link for each person to hand over yourself. "}{org && "Whoever has an account already is added without one. An invite gives no other right."}</p>
            <div>
              <Label htmlFor="invite-list" className="mb-1.5 text-small font-semibold">Emails</Label>
              <textarea id="invite-list" rows={5} required autoFocus value={list} onChange={(e) => setList(e.target.value)} className="input font-mono" spellCheck={false}
                autoComplete="off" placeholder={"ana@example.com\nben@example.com"} aria-describedby="invite-hint" />
              <div className="mt-1.5 flex flex-wrap items-center gap-x-3 gap-y-1.5">
                <p id="invite-hint" className="min-w-[min(100%,14rem)] flex-1 text-small text-muted">One to a line, or copied from a sheet or a mail program.</p>
                <Button type="button" variant="normal" size="sm" onClick={() => file.current?.click()}><FileText aria-hidden /> Read a CSV file</Button>
                <input ref={file} type="file" hidden aria-label="CSV file" accept=".csv,.tsv,.txt,text/csv,text/plain" onChange={(e) => {
                  const f = e.currentTarget.files?.[0]
                  e.currentTarget.value = ""
                  if (!f) return
                  setUnread(f.size > 200_000 ? "That file is too large for a list of people." : "")
                  if (f.size <= 200_000) f.text().then(setList, () => setUnread("That file could not be read."))
                }} />
              </div>
              {unread && <Note tone="bad" role="alert" className="mt-2">{unread}</Note>}
            </div>
            {mine.length > 0 && (
              <div>
                <Label htmlFor="invite-class" className="mb-1.5 text-small font-semibold">Class</Label>
                <select id="invite-class" value={into} onChange={(e) => setInto(Number(e.target.value))} className="input">
                  <option value={0}>No Class</option>
                  {mine.map((c) => <option key={c.id} value={c.id}>{c.name}</option>)}
                </select>
              </div>
            )}
            <div>
              <Label htmlFor="invite-days" className="mb-1.5 text-small font-semibold">The links work for</Label>
              <select id="invite-days" value={days} onChange={(e) => setDays(Number(e.target.value))} className="input">
                {[7, 14, 30].map((n) => <option key={n} value={n}>{n} days</option>)}
              </select>
            </div>
            {check.isError && <Note tone="bad" role="alert">{check.error.message}</Note>}
            <div className="flex flex-wrap gap-2">
              <Button type="submit" disabled={check.isPending || invite.isPending || !list.trim()}>{check.isPending || invite.isPending ? "Checking..." : org ? "Make the links" : "Check the list"}</Button>
              <Button type="button" variant="plain" onClick={onClose}>Close</Button>
            </div>
          </form>
        )}
    </section>
  )
}

/** What happens to one person of the list, in words. */
function fate(p: Invited, renew: boolean) {
  const link = p.state === "new" ? "New" : p.state === "account" ? "Has an account"
    : p.state === "expired" ? p.link ? "Their invite ran out: gets a new link" : "Their invite ran out. Whoever invited them, or an Admin, makes a new link"
    : p.state === "disabled" ? "Is disabled, so no link would work"
    : p.state === "deleting" ? "No link"
    : renew && p.renews ? "Gets a new link, and the one before stops working" : "Invited already, and their link still works"
  return `${link}.`
}

/** What they belong to now, and what they would. */
const nowOf = (p: Invited, org?: string) => [org && p.member && org, ...p.in].filter(Boolean).join(", ")
const thenOf = (p: Invited, name?: string, org?: string) => [org && (p.member || p.enters) && org, ...p.in, name && p.joins && !p.in.includes(name) && name].filter(Boolean).join(", ")

/** Someone in the list, by name where they have one that whoever asks may know. */
const Listed = ({ p }: { p: Invited }) => <span className="[overflow-wrap:anywhere]">{p.name && <b className="block">{p.name}</b>}<span className={p.name ? "text-small text-muted" : ""}>{p.email}</span></span>

/** What the list would do, before anything is made. */
function Plan({ plan, name, group, org, busy, error, onGo, onBack }: {
  plan: InviteList; name: string; group?: string; org?: string; busy: boolean; error?: string; onGo: (renew: boolean) => void; onBack: () => void
}) {
  const [renew, setRenew] = useState(false)
  const gets = (p: Invited) => p.link || renew && p.renews
  const links = plan.people.filter(gets).length
  const joins = plan.people.filter((p) => p.joins || p.enters).length
  const others = plan.people.filter((p) => !gets(p) && (p.joins || p.enters)).length
  const open = plan.people.filter((p) => p.renews && !p.link).length
  return (
    <div className="grid gap-3">
      <p role="status" className="text-small text-muted">
        {links ? `${people(links)} will get an invite link` : "Nobody gets a link"}{joins > 0 && `, and ${joins} will join ${name}`}{plan.people.some((p) => p.why) && `. ${plan.people.filter((p) => p.why).length} cannot`}. Nothing is made yet.
      </p>
      {plan.wrong.length > 0 && (
        <Note tone="warn">
          <b>{plan.wrong.length === 1 ? "1 entry is left out" : `${plan.wrong.length} entries are left out`}</b>
          <ul className="mt-1 max-h-48 overflow-y-auto" tabIndex={plan.wrong.length > 6 ? 0 : undefined} aria-label="Left out">
            {plan.wrong.map((w, i) => <li key={i} className="[overflow-wrap:anywhere]">Line {w.line}, <code>{w.text}</code>: {w.why}</li>)}
          </ul>
        </Note>
      )}
      {open > 0 && (
        <label className="flex items-start gap-2 text-small">
          <input type="checkbox" className="mt-1" checked={renew} disabled={busy} onChange={(e) => setRenew(e.target.checked)} />
          <span>Make a new link for the {open === 1 ? "one" : open} invited already. The link they have stops working.</span>
        </label>
      )}
      {error && <Note tone="bad" role="alert">{error}</Note>}
      <div className="flex flex-wrap gap-2">
        {links + joins > 0 && <Button disabled={busy} onClick={() => onGo(renew)}>{links ? `Invite ${people(links)}${others ? ` and add ${others}` : ""}` : `Put ${people(joins)} in ${name}`}</Button>}
        <Button variant="edit" disabled={busy} onClick={onBack}>Change the list</Button>
      </div>
      {plan.people.length > 0 && (
        <Table label="People on the list" head={["Person", "Now", "Then", "What happens"]}>
          {plan.people.map((p) => (
            <tr key={p.email}>
              <td><Listed p={p} /></td>
              <Cell label="Now"><span className="text-muted">{nowOf(p, org) || "-"}</span></Cell>
              <Cell label="Then">{p.joins || p.enters ? <b>{thenOf(p, group, org)}</b> : <span className="text-muted">{nowOf(p, org) || "-"}</span>}</Cell>
              <Cell label="What happens"><span className={gets(p) || p.joins || p.enters ? "" : "text-muted"}>{fate(p, renew)} {p.why && <span className="block text-gold">{p.why}</span>}</span></Cell>
            </tr>
          ))}
        </Table>
      )}
    </div>
  )
}

/** One field of a CSV file. A sheet would run what begins like a formula, so that is kept as text. */
const field = (s: string) => `"${(/^[=+\-@]/.test(s) ? "'" + s : s).replaceAll('"', '""')}"`

/** The links made, to copy or download while they show. */
function Links({ done, name, onClose, onAgain }: { done: InviteList; name: string; onClose: () => void; onAgain: (emails: string[]) => void }) {
  const made = done.people.filter((p) => p.url)
  const joined = done.people.filter((p) => (p.joins || p.enters) && !p.failed).length
  const failed = done.people.filter((p) => p.failed)
  const save = () => {
    const csv = "email,link\r\n" + made.map((p) => `${field(p.email)},${field(p.url!)}\r\n`).join("")
    const a = Object.assign(document.createElement("a"), { href: URL.createObjectURL(new Blob([csv], { type: "text/csv" })), download: "guildhall-invites.csv" })
    a.click()
    setTimeout(() => URL.revokeObjectURL(a.href), 60_000) // some browsers read it only after the click
  }
  return (
    <div className="grid gap-3">
      <p className="text-small text-muted">
        {joined > 0 && `${people(joined)} joined ${name}. `}
        {made.length > 0 ? <>Each link works once, until {until(done.expiresAt!)}. <b className="text-ink">The links show only now</b>: copy or download them before you close this.</> : "No link was made."}
      </p>
      {failed.length > 0 && (
        <Note tone="warn" role="alert">
          <b>{people(failed.length)} {failed.length === 1 ? "was" : "were"} left alone</b>
          <ul className="mt-1">{failed.map((p) => <li key={p.email} className="[overflow-wrap:anywhere]">{p.email}: {p.why}</li>)}</ul>
          <Button type="button" variant="normal" size="sm" className="mt-2" onClick={() => onAgain(failed.map((p) => p.email))}>Look at {failed.length === 1 ? "them" : `the ${failed.length}`} again</Button>
        </Note>
      )}
      <div className="flex flex-wrap gap-2">
        {made.length > 1 && <CopyButton label="Copy all" text={made.map((p) => `${p.email}\t${p.url}`).join("\n")} />}
        {made.length > 1 && <Button variant="normal" size="sm" onClick={save}><Download aria-hidden /> Download as CSV</Button>}
        <Button variant="plain" size="sm" onClick={onClose}>Close</Button>
      </div>
      {made.length > 0 && (
        <Table label="Invite links" head={["Person", "Link"]}>
          {made.map((p) => (
            <tr key={p.email}>
              <td className="[overflow-wrap:anywhere]">{p.email}</td>
              <Cell label="Link">
                <span className="flex gap-2">
                  <Input readOnly value={p.url} aria-label={`Invite link for ${p.email}`} onFocus={(e) => e.currentTarget.select()} className="min-w-0 font-mono" />
                  <CopyButton text={p.url!} className="h-8" />
                </span>
              </Cell>
            </tr>
          ))}
        </Table>
      )}
    </div>
  )
}

/** A link that sets a new password, for whoever made it to hand over. */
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
