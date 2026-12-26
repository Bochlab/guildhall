import type { Class, Invite, Invited, InviteList, InviteRequest } from "@/api/types"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { Download, FileText } from "lucide-react"
import { useEffect, useId, useRef, useState } from "react"
import { api } from "@/api/client"
import { CopyButton } from "@/components/more"
import { Button, Input, Label, Note } from "@/components/ui"
import { until } from "@/lib/format"
import { Cell, Table } from "./Listing"

const people = (n: number) => `${n} ${n === 1 ? "person" : "people"}`

const linksOf = (done: InviteList) => {
  const n = done.people.filter((p) => p.url).length
  return n ? `${n} invite ${n === 1 ? "link" : "links"}` : "Done"
}

/** Invites one person or a whole class: the list, then what it would do, then the links, which are shown this once.
 * classId: the Class picked at first. */
export function InviteForm({ onClose, classId = 0 }: { onClose: () => void; classId?: number }) {
  const qc = useQueryClient()
  const classes = useQuery({ queryKey: ["classes"], queryFn: () => api<Class[]>("/api/classes") })
  const [list, setList] = useState("")
  const [into, setInto] = useState(classId)
  const [days, setDays] = useState(14)
  const [plan, setPlan] = useState<InviteList>()
  const [unread, setUnread] = useState("")
  const file = useRef<HTMLInputElement>(null)
  const check = useMutation({
    mutationFn: () => api<InviteList>("/api/invites", { list, classId: into, renew: false, check: true, days } satisfies InviteRequest),
    onSuccess: setPlan,
  })
  const invite = useMutation({
    mutationFn: (renew: boolean) => api<InviteList>("/api/invites", { list, classId: into, renew, check: false, days } satisfies InviteRequest),
    onSuccess: () => ["people", "classes", "class-progress", "assignments"].forEach((k) => qc.invalidateQueries({ queryKey: [k] })),
  })
  const mine = (classes.data ?? []).filter((c) => c.yours)
  const name = classes.data?.find((c) => c.id === into)?.name ?? "the Class"
  const step = invite.data ? "links" : plan ? "plan" : "list"
  // Each step takes the place of the one before, and the focus goes with it.
  const top = useRef<HTMLHeadingElement>(null)
  const was = useRef(step)
  useEffect(() => { if (was.current !== step) top.current?.focus(); was.current = step }, [step])
  const title = step === "links" ? linksOf(invite.data!) : step === "plan" ? "Before anyone is invited" : "Invite people"
  return (
    <section className={`panel mb-4.5 ${step === "list" ? "max-w-xl" : "max-w-4xl"}`} aria-labelledby="invite-title">
      <h2 id="invite-title" ref={top} tabIndex={-1} className="section-title mb-1">{title}</h2>
      {invite.data ? <Links done={invite.data} name={name} onClose={onClose} />
        : plan ? <Plan plan={plan} name={name} busy={invite.isPending} error={invite.error?.message}
          onGo={(renew) => invite.mutate(renew)} onBack={() => { invite.reset(); setPlan(undefined) }} />
        : (
          <form className="grid gap-3" onSubmit={(e) => { e.preventDefault(); check.mutate() }}>
            <p className="text-small text-muted">Guildhall sends no email: you get a link for each person to hand over yourself.</p>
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
              <Button type="submit" disabled={check.isPending || !list.trim()}>{check.isPending ? "Checking..." : "Check the list"}</Button>
              <Button type="button" variant="plain" onClick={onClose}>Close</Button>
            </div>
          </form>
        )}
    </section>
  )
}

/** What happens to one person of the list, in words. */
function fate(p: Invited, renew: boolean, name: string) {
  const link = p.state === "new" ? "New" : p.state === "account" ? "Has an account"
    : p.state === "expired" ? p.link ? "Their invite ran out: gets a new link" : "Their invite ran out. Whoever invited them, or an Admin, makes a new link"
    : p.state === "disabled" ? "Is disabled, so no link would work"
    : p.state === "deleting" ? "No link"
    : renew && p.renews ? "Gets a new link, and the one before stops working" : "Invited already, and their link still works"
  const others = p.in.filter((c) => c !== name)
  const move = p.why ?? (p.joins ? `Joins ${name}${others.length ? `, and stays in ${others.join(", ")}` : ""}.` : p.in.includes(name) ? `Is in ${name}.` : "")
  return `${link}. ${move}`.trim()
}

/** What the list would do, before anything is made. */
function Plan({ plan, name, busy, error, onGo, onBack }: {
  plan: InviteList; name: string; busy: boolean; error?: string; onGo: (renew: boolean) => void; onBack: () => void
}) {
  const [renew, setRenew] = useState(false)
  const gets = (p: Invited) => p.link || renew && p.renews
  const links = plan.people.filter(gets).length
  const joins = plan.people.filter((p) => p.joins).length
  const open = plan.people.filter((p) => p.renews && !p.link).length
  return (
    <div className="grid gap-3">
      <p role="status" className="text-small text-muted">
        {links ? `${people(links)} will get an invite link` : "Nobody gets a link"}{joins > 0 && `, and ${joins} will join ${name}`}. Nothing is made yet.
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
        {links + joins > 0 && <Button disabled={busy} onClick={() => onGo(renew)}>{links ? `Invite ${people(links)}` : `Put ${people(joins)} in ${name}`}</Button>}
        <Button variant={links + joins > 0 ? "plain" : "normal"} disabled={busy} onClick={onBack}>Change the list</Button>
      </div>
      {plan.people.length > 0 && (
        <Table label="People on the list" head={["Person", "What happens"]}>
          {plan.people.map((p) => (
            <tr key={p.email}>
              <td className="[overflow-wrap:anywhere]">{p.email}</td>
              <Cell label="What happens"><span className={gets(p) || p.joins ? "" : "text-muted"}>{fate(p, renew, name)}</span></Cell>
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
function Links({ done, name, onClose }: { done: InviteList; name: string; onClose: () => void }) {
  const made = done.people.filter((p) => p.url)
  const joined = done.people.filter((p) => p.joins).length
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
