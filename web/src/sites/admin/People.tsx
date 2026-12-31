import { useMutation, useQuery, useQueryClient, type UseQueryResult } from "@tanstack/react-query"
import { LogOut, UserPlus } from "lucide-react"
import { type ReactNode, useState } from "react"
import { Link, useSearchParams } from "react-router"
import { api, ApiError } from "@/api/client"
import type { Class, EraseRequest, Invite, LMS, Me, NameRequest, Person, PersonImpact, PersonUpdate, Receipt, SessionsRevoked, SetupStatus, SSOLink } from "@/api/types"
import { Badge, Button, Input, nameOf, Note, PageHeader, ReadError, ReadState, roleOf } from "@/components/ui"
import { ConfirmWindow, Window } from "@/components/Window"
import { minute } from "@/lib/format"
import { goesText, retainedText, staysText } from "@/lib/retained"
import { InviteForm, LinkToCopy } from "@/shared/InviteForm"
import { ClassesOf } from "@/shared/ClassesOf"
import { Listing, paged } from "@/shared/Listing"
import { usePage } from "@/shared/page"
import { useLive } from "@/shared/live"
import { PeopleTable, stateOf } from "@/shared/PeopleTable"
import { useMe } from "@/shared/me"

const ROLES = ["Learner", "Author", "Instructor", "Instructor and Author", "Admin"]

// What Ludus last reported of the person's own ansible.windows, which Guildhall's grader runs on Windows VMs.
// A receipt names a version, never the files.
function ReceiptBadge({ receipt: r }: { receipt: Receipt }) {
  const [tone, label, note] =
    r.state === "stock" ? ["ok" as const, "ansible.windows stock", `the ${r.version} Ludus installs`]
    : r.state === "changed" ? ["bad" as const, `ansible.windows ${r.version} changed`, `Ludus installs ${r.expected}: Windows-graded Range Units are refused`]
    : ["warn" as const, `ansible.windows ${r.state}`, `${r.state === "missing" ? "Ludus lists no own copy" : "no version Guildhall can check"}: Windows Exams are refused`]
  return (
    <div>
      <Badge tone={tone}>{label}</Badge>
      <span className="mt-0.5 block text-small text-muted">{note} · checked {minute(r.checkedAt)}</span>
    </div>
  )
}

/** Someone another LMS launched. */
function LMSBadge({ id }: { id: number }) {
  const all = useQuery({ queryKey: ["lms"], queryFn: () => api<LMS[]>("/api/lms") })
  return <Badge tone="info">From {all.data?.find((l) => l.id === id)?.name ?? "another LMS"}</Badge>
}

export function People() {
  const me = useMe()
  const l = usePage<Person>("people", "/api/people/page")
  const classes = useQuery({ queryKey: ["classes"], queryFn: () => api<Class[]>("/api/classes") })
  const [inviting, setInviting] = useState(false)
  const [revoking, setRevoking] = useState(false)
  // Ends every login but this Admin's own.
  const revoke = useMutation({ mutationFn: () => api<SessionsRevoked>("/api/sessions/revoke", {}), onSuccess: () => setRevoking(false) })
  const className = new Map((classes.data ?? []).map((c) => [c.id, c.name]))
  // ?person= opens one person.
  const [params, setParams] = useSearchParams()
  const id = params.get("person")
  const person = useLive<Person>(["people", id], `/api/people/${encodeURIComponent(id ?? "")}`, { enabled: id !== null })
  const missing = person.error instanceof ApiError && person.error.status === 404
  // Their row says enough to open the window at once.
  const one = missing || id === null ? undefined : person.data ?? l.data?.items.find((p) => String(p.id) === id)
  return (
    <>
      <PageHeader title="People">
        {!inviting && <Button onClick={() => setInviting(true)}><UserPlus aria-hidden /> Invite people</Button>}
      </PageHeader>
      {inviting && <InviteForm onClose={() => setInviting(false)} />}
      <ReadState query={classes} what="Classes" />
      {id !== null && !missing && !one && <ReadState query={person} what="person" />}
      {missing && <Note tone="warn" role="alert" className="mb-4">There is no such person here. Below is everyone there is now.</Note>}
      <Listing what="people" {...paged(l)} empty={null}>
        <PeopleTable people={l.data?.items ?? []} me={me?.email} className={(p) => p.classIds.map((c) => className.get(c)).filter(Boolean).join(", ") || (p.classIds.length && !classes.data ? "Unavailable" : undefined)} to={(p) => `?person=${p.id}`}
        role={(p) => (p.lms ? <LMSBadge id={p.lms} /> : undefined)}
        status={(p) => p.windowsGrader && p.windowsGrader.state !== "stock" ? <span className="flex flex-wrap items-center gap-1.5">{stateOf(p)}<Badge tone="warn">Windows grading held</Badge></span> : stateOf(p)} />
      </Listing>
      {l.data?.total === 1 && <p className="mt-3 text-small text-muted">Just you so far. Make an invite link and hand it to someone: they choose a password and start as a learner.</p>}
      <Button variant="danger" size="sm" className="mt-8" onClick={() => { revoke.reset(); setRevoking(true) }}><LogOut aria-hidden /> Sign everyone out</Button>
      <div role="status">
        {revoke.isSuccess && <Note tone="ok" className="mt-3">Signed everyone else out: {revoke.data.ended === 1 ? "1 login" : `${revoke.data.ended} logins`} ended. Each person signs in again.</Note>}
      </div>
      {revoking && (
        <ConfirmWindow title="Sign everyone out?" action="Sign everyone out" busy={revoke.isPending} onConfirm={() => revoke.mutate()} onCancel={() => setRevoking(false)}>
          Every login ends at once, on every device, except in this browser. People sign in again with their password or single sign-on; nothing else changes.
          A desktop already open may keep running until it closes.
          {revoke.isError && <p role="alert" className="mt-2 text-danger">{revoke.error.message}</p>}
        </ConfirmWindow>
      )}
      {one && me && <OnePerson key={one.id} p={one} me={me} classes={classes.data} reads={<>{person.isError && <ReadState query={person} what="person" />}<ReadState query={classes} what="Classes" /></>} locked={person.isError} classLocked={!classes.isSuccess} onClose={() => setParams({}, { replace: true })} />}
    </>
  )
}

/** A line of the person's window. */
const Line = ({ label, children }: { label: string; children: ReactNode }) => (
  <div className="grid gap-1.5 border-t border-line py-3"><h3 className="part">{label}</h3>{children}</div>
)

/** One person, with everything an Admin may change about them. */
function OnePerson({ p, me, classes, reads, locked, classLocked, onClose }: {
  p: Person; me: Me; classes?: Class[]; reads: ReactNode; locked: boolean; classLocked: boolean; onClose: () => void
}) {
  const qc = useQueryClient()
  const sso = useQuery({ queryKey: ["setup"], queryFn: () => api<SetupStatus>("/api/setup") }).data?.sso ?? false
  const [confirm, setConfirm] = useState(false)
  const [removing, setRemoving] = useState(false)
  const [erasing, setErasing] = useState(false)
  const [linking, setLinking] = useState(false)
  const done = () => qc.invalidateQueries({ queryKey: ["people"] })
  const update = useMutation({ mutationFn: (u: PersonUpdate) => api<Person>(`/api/people/${p.id}`, u), onSuccess: done })
  const link = useMutation({
    mutationFn: (ludusUserID: string) => api(`/api/people/${p.id}/ludus-user`, { ludusUserID }),
    onSuccess: () => { setLinking(false); done() },
  })
  const del = useMutation({
    mutationFn: () => api(`/api/people/${p.id}/delete-ludus-user`, {}),
    onSuccess: () => { setConfirm(false); qc.invalidateQueries() },
  })
  // An open link lets the person's next verified single sign-on link them, once.
  const ssoLink = useMutation({ mutationFn: (open: boolean) => api<Person>(`/api/people/${p.id}/sso-link`, { open } satisfies SSOLink), onSuccess: done })
  const reset = useMutation({ mutationFn: () => api<Invite>(`/api/people/${p.id}/reset-link`, {}) })
  const remove = useMutation({
    mutationFn: () => api(`/api/people/${p.id}/delete`, {}),
    onSuccess: () => { onClose(); qc.invalidateQueries() },
  })
  // What a removal would take, read before the Delete is offered: learning records keep the person.
  const impact = useQuery({ queryKey: ["impact", p.id], queryFn: () => api<PersonImpact>(`/api/people/${p.id}/impact`), enabled: removing || erasing, staleTime: 0 })
  const self = p.email === me.email
  const roles = { isAdmin: p.isAdmin, isInstructor: p.isInstructor, isAuthor: p.isAuthor, disabled: p.disabled }
  const error = update.error ?? link.error ?? ssoLink.error ?? reset.error
  return (
    <Window side title={p.actor || nameOf(p.email)} line={<span className="[overflow-wrap:anywhere]">{p.email}</span>} onClose={onClose}>
      <div className="mt-4">{reads}</div>
      <fieldset className="min-w-0" disabled={locked}>
        {!p.deleting && <Line label="Name"><NameOf p={p} onDone={done} /></Line>}
        <Line label="Role">
          {p.lms ? <>
            <LMSBadge id={p.lms} />
            <p className="text-small text-muted">They can open only what their LMS launches. They cannot have a role, a Class or an Assignment here.</p>
          </> : self ? <span>{roleOf(p)}. Another Admin changes yours.</span> : (
            <select aria-label={`Role of ${p.email}`} value={roleOf(p)} disabled={update.isPending || p.deleting} className="input"
              onChange={(e) => update.mutate({ ...roles, isAdmin: e.target.value === "Admin", isInstructor: e.target.value.startsWith("Instructor"), isAuthor: e.target.value.endsWith("Author") })}>
              {ROLES.map((r) => <option key={r}>{r}</option>)}
            </select>
          )}
        </Line>
        {!p.lms && classes && <Line label="Classes"><fieldset disabled={classLocked}><ClassesOf p={p} classes={classes} /></fieldset></Line>}
        <Line label="Sign-in">
          <span className="flex flex-wrap items-center gap-1.5">
            {stateOf(p) ?? "Active"}
            {p.invitedBy && <span className="text-small text-muted [overflow-wrap:anywhere]">Invited by {p.invitedBy}</span>}
            {sso && p.ssoLinkOpen
              ? <Badge tone="warn">SSO link open</Badge>
              : sso && p.ssoLinked && <Badge tone="info">SSO linked</Badge>}
          </span>
          {sso && !p.lms && !p.deleting && (
            <p id="sso-help" className="text-small text-muted">
              {p.invited ? "Until the invite expires, they can use its link or sign in for the first time with single sign-on (SSO) using this email."
                : p.ssoLinkOpen ? "The next unlinked identity with this verified email can link once, until you close the link. Signing in with the current identity leaves the link open."
                : p.ssoLinked ? "They sign in with a linked identity. Allowing a new link lets a different identity with this verified email replace it."
                : "Allow a link so their next single sign-on (SSO) with this verified email connects to this account. Their password, logins and API keys end then."}
            </p>
          )}
          <span className="flex flex-wrap gap-1.5">
            {/* An invite already lets the person's first single sign-on in, so it needs no separate link. */}
            {sso && !p.deleting && !p.invited && !p.lms && (
              <Button size="sm" variant="normal" disabled={ssoLink.isPending} onClick={() => ssoLink.mutate(!p.ssoLinkOpen)}
                aria-describedby="sso-help">
                {p.ssoLinkOpen ? "Close SSO link" : "Allow SSO link"}<span className="sr-only"> for {p.email}</span>
              </Button>
            )}
            {!self && !p.disabled && !p.invited && !p.lms && (
              <Button size="sm" variant="normal" disabled={reset.isPending} onClick={() => reset.mutate()}>Make reset link<span className="sr-only"> for {p.email}</span></Button>
            )}
            {!self && !p.deleting && <Button size="sm" variant={p.disabled ? "add" : "danger"} disabled={update.isPending} onClick={() => update.mutate({ ...roles, disabled: !p.disabled })}
              aria-label={`${p.disabled ? "Enable" : "Disable"} ${p.email}`}>{p.disabled ? "Enable" : "Disable"}</Button>}
          </span>
          {reset.data && !p.disabled && (
            <div>
              <LinkToCopy what="Reset link" link={reset.data} />
              <p className="mt-1.5 text-small text-muted">Hand it only to them: whoever has it can take the account. It works once, sets a new password and signs them out everywhere else. A newer link ends it.</p>
            </div>
          )}
        </Line>
        <Line label="Ludus user">
          {p.ludusUserID ? <span className="flex flex-wrap items-center gap-1.5"><span className="font-mono text-small">{p.ludusUserID}</span>{p.ludusUserLinked && <Badge tone="info">linked</Badge>}</span>
            : <span>{p.ludusUserUnsure ? "Not confirmed by Ludus." : "Made at their first launch."}</span>}
          {p.ludusUserID && p.ludusUserLinked && <p className="text-small text-muted">Guildhall never deletes this linked Ludus user.</p>}
          {p.ludusUserID && p.windowsGrader && <ReceiptBadge receipt={p.windowsGrader} />}
          {!p.ludusUserID && !p.deleting && !linking && (
            <Button size="sm" variant="normal" className="w-fit" onClick={() => setLinking(true)} aria-label={`Link existing Ludus user to ${p.email}`}>Link existing</Button>
          )}
          {linking && (
            <form className="flex flex-wrap gap-1.5" onSubmit={(e) => { e.preventDefault(); link.mutate(String(new FormData(e.currentTarget).get("user"))) }}>
              <Input name="user" required autoFocus aria-label="Ludus user ID" placeholder="Ludus user ID" className="min-w-36 flex-1 font-mono" />
              <Button type="submit" variant="normal" disabled={link.isPending}>Link</Button>
              <Button type="button" variant="plain" onClick={() => setLinking(false)}>Cancel</Button>
            </form>
          )}
          {!self && p.disabled && p.ludusUserID && !p.deleting && (
            <p className="text-small text-muted">{p.ludusUserLinked
              ? "Disabled here, they still have this Ludus user's own key and reach their Ranges over WireGuard, until you take both away in Ludus."
              : "A Ludus key they were shown stops working within minutes. A WireGuard config they downloaded reaches their Ranges until the Ludus user is deleted."}</p>
          )}
          {!self && p.disabled && (p.ludusUserID || p.ludusUserUnsure) && !p.deleting && (
            <Button size="sm" variant="danger" className="w-fit" onClick={() => setConfirm(true)}>{p.ludusUserLinked ? "Destroy Ranges and unlink" : "Delete Ludus user and Ranges"}</Button>
          )}
        </Line>
        <Line label="Audit"><Link to={`/admin/audit?by=${encodeURIComponent(p.email)}`} className="w-fit text-small font-semibold text-accent hover:underline">What they did</Link></Line>
        {error && <Note tone="bad" role="alert" className="mb-3">{error.message}</Note>}
        {!self && (
          <Line label="Account">
            {p.disabled || p.invited ? (
              <span className="flex flex-wrap gap-1.5">
                {/* Again sends the work once more, should a Range or Ludus stop the first try. */}
                {!p.erasing && <Button size="sm" variant="danger" onClick={() => setRemoving(true)} aria-label={`${p.deleting ? "Delete again" : "Delete"} ${p.email}`}>{p.deleting ? "Delete again" : "Delete"}</Button>}
                {p.disabled && <Button size="sm" variant="danger" onClick={() => setErasing(true)} aria-label={`${p.erasing ? "Erase again" : "Erase"} ${p.email}`}>{p.erasing ? "Erase again" : "Erase with records"}</Button>}
              </span>
            ) : <span className="text-small text-muted">Disable them first to delete or erase the account.</span>}
          </Line>
        )}
        {confirm && (
          <ConfirmWindow title={`Delete what ${p.email} has in Ludus?`} action="Delete" disabled={locked} busy={del.isPending}
            onConfirm={() => del.mutate()} onCancel={() => setConfirm(false)}>
            {p.ludusUserLinked
              ? "Guildhall destroys every Range it made for this person, then unlinks their Ludus user. The Ludus user and its other ranges stay."
              : p.ludusUserUnsure ? "Guildhall asked Ludus to make a user for this person and never got the answer. It destroys every Range it made for them, then looks for that user and deletes it, with its empty default Range. This can take 5 minutes."
              : "Guildhall destroys every Range it made for this person, then deletes their Ludus user. Work on those Ranges is lost. Every other Range they hold in Ludus stays, their default Range too: remove those in Ludus if no one needs them."}
            {del.isError && <p role="alert" className="mt-2 text-danger">{del.error.message}</p>}
          </ConfirmWindow>
        )}
        {erasing && <EraseWindow p={p} impact={impact} locked={locked} onCancel={() => setErasing(false)} onDone={() => { onClose(); qc.invalidateQueries() }} />}
        {/* Delete says what it would do only once Guildhall has read what they hold: checking, unreadable and kept say so
            in neutral words, and only a person who can be deleted reads the irreversible ones. */}
        {removing && impact.data?.retained && !impact.isFetching && !impact.isError && (
          <ConfirmWindow title={`${p.email} keeps their learning records`} onCancel={() => setRemoving(false)}
            extra={<Note tone="warn" role="status" className="mt-3">{retainedText(impact.data, p.disabled)}</Note>}>
            {p.disabled ? `${p.email} is disabled, so they can no longer sign in. Guildhall keeps them, with their records, and changes nothing.` : "Guildhall keeps this person and changes nothing."}
          </ConfirmWindow>
        )}
        {removing && !(impact.data?.retained && !impact.isFetching && !impact.isError) && (
          <ConfirmWindow title={impact.data && !impact.isFetching && !impact.isError ? `Delete ${p.email} for good?` : `Delete ${p.email}?`} action="Delete" busy={remove.isPending} disabled={locked || !impact.data || impact.isError || impact.isFetching}
            onConfirm={() => remove.mutate()} onCancel={() => setRemoving(false)}
            extra={impact.isError && <ReadError what={`${p.email}'s records`} error={impact.error} onRetry={() => impact.refetch()} retrying={impact.isFetching} className="mt-3" />}>
            {impact.isError ? "Nothing changes until Guildhall can say what they hold." : !impact.data || impact.isFetching ? <span role="status">Checking {p.email}'s records...</span> : <>
              They can no longer sign in.{" "}
              {p.ludusUserID
                ? p.ludusUserLinked
                  ? "Guildhall destroys every Range it made for them and unlinks their Ludus user, which stays, then removes them."
                  : "Guildhall destroys every Range it made for them and deletes their Ludus user, then removes them. Work on those Ranges is lost. Every other Range they hold in Ludus stays, their default Range too: remove those in Ludus if no one needs them."
                : p.invited ? "Their invite link stops working." : "Guildhall removes them."}{" "}
              The audit keeps its lines about them. The email can be invited again, and someone who signs in with SSO comes back as a new person.
            </>}
            {remove.isError && <p role="alert" className="mt-2 text-danger">{remove.error.message}</p>}
          </ConfirmWindow>
        )}
      </fieldset>
    </Window>
  )
}

/** The name somebody goes by, which an Admin may put right. */
function NameOf({ p, onDone }: { p: Person; onDone: () => void }) {
  const qc = useQueryClient()
  const save = useMutation({ mutationFn: (name: string) => api(`/api/people/${p.id}/name`, { name } satisfies NameRequest), onSuccess: () => { onDone(); void qc.invalidateQueries({ queryKey: ["names"] }) } })
  return (
    <form className="flex flex-wrap gap-1.5" onSubmit={(e) => { e.preventDefault(); save.mutate(String(new FormData(e.currentTarget).get("name")).trim()) }}>
      <Input name="name" maxLength={80} autoComplete="off" defaultValue={p.name} placeholder={p.email.split("@")[0]} aria-label={`Name of ${p.email}`} className="min-w-36 flex-1" />
      <Button type="submit" variant="normal" disabled={save.isPending}>Save name</Button>
      {save.isSuccess && <p role="status" className="w-full text-small text-green">Name saved.</p>}
      {save.isError && <p role="alert" className="w-full text-small text-danger">{save.error.message}</p>}
    </form>
  )
}

/** Erases a person with their records, once the Admin has read what goes and what stays and typed whom it is about. */
function EraseWindow({ p, impact, locked, onCancel, onDone }: { p: Person; impact: UseQueryResult<PersonImpact>; locked: boolean; onCancel: () => void; onDone: () => void }) {
  const [typed, setTyped] = useState("")
  const erase = useMutation({ mutationFn: () => api(`/api/people/${p.id}/erase`, { email: typed } satisfies EraseRequest), onSuccess: onDone })
  const n = impact.isFetching || impact.isError ? undefined : impact.data
  if (n?.eraseWaits) return <ConfirmWindow title={`Erase ${p.email}: not yet`} onCancel={onCancel} extra={<Note tone="warn" role="status" className="mt-3">{n.eraseWaits[0].toUpperCase() + n.eraseWaits.slice(1)}.</Note>}>Nothing has changed.</ConfirmWindow>
  const goes = n && goesText(n), stays = n && staysText(n)
  const same = typed.trim().toLowerCase() === p.email.toLowerCase()
  return (
    <ConfirmWindow title={`Erase ${p.email} for good?`} action="Erase" busy={erase.isPending} disabled={locked || !n || !same} onConfirm={() => erase.mutate()} onCancel={onCancel}
      extra={<>
        {impact.isError && <ReadError what={`${p.email}'s records`} error={impact.error} onRetry={() => impact.refetch()} retrying={impact.isFetching} className="mt-3" />}
        {n && <div className="mt-3 grid gap-3 text-small">
          <section aria-labelledby="goes"><h3 id="goes" className="part">Goes</h3>
            <ul className="grid list-disc gap-0.5 pl-4.5">
              <li>Their account{goes!.length > 0 && `, with ${goes!.join(", ")}`} and every statement</li>
              {(p.ludusUserID || p.ludusUserUnsure) && <li>{p.ludusUserLinked && p.ludusUserID ? "The link to their Ludus user, which stays in Ludus" : "The Ludus user Guildhall made for them"}</li>}
              <li>Their places in Classes, Organizations, qualifications, Assignments and Scoreboards</li>
              <li>Every export kept here, as any may hold them</li>
            </ul></section>
          <section aria-labelledby="stays"><h3 id="stays" className="part">Stays</h3>
            <ul className="grid list-disc gap-0.5 pl-4.5">
              <li>{stays!.length > 0 ? `What others use, as made by an "erased person": ${stays!.join(", ")}` : "Nothing they made that others use"}</li>
              <li>The audit of what they did, without their email</li>
              <li><b>Backups made before today still hold them</b>, and restoring one brings them back</li>
              <li>What left Guildhall: files you downloaded, another record store, an LMS that launched them, Git repositories</li>
            </ul></section>
          <div><label htmlFor="erase-email" className="slot-label">Type {p.email} to confirm</label>
            <Input id="erase-email" value={typed} onChange={(e) => setTyped(e.target.value)} autoComplete="off" spellCheck={false} /></div>
        </div>}
        {erase.isError && <p role="alert" className="mt-2 text-small text-danger">{erase.error.message}</p>}
      </>}>
      {impact.isError ? "Nothing changes until Guildhall can say what they hold." : !n ? <span role="status">Checking {p.email}'s records...</span> : "This cannot be undone."}
    </ConfirmWindow>
  )
}
