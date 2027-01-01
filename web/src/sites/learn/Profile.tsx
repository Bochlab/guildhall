import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { KeyRound, Lock, LogOut, Plus, SquareTerminal } from "lucide-react"
import { useState, type FormEvent } from "react"
import { Link, useLocation } from "react-router"
import { api } from "@/api/client"
import { CopyButton } from "@/components/more"
import { Avatar, avatarOf, AVATARS, Badge, Bar, Button, Input, Label, Loading, nameOf, Note, ReadError, useLogout } from "@/components/ui"
import { levelProgress } from "@/lib/level"
import { day, minute } from "@/lib/format"
import type { AvatarRequest, Key, LudusKey, Me, NameRequest, PasswordRequest } from "@/api/types"
import { isAuthor } from "@/shared/ForgeLink"
import { ConfirmWindow } from "@/components/Window"
import { KeyFields, KeyFor, MadeKey, OPENS, useMakeKey } from "@/shared/MakeKey"
import { roleOfMe } from "@/lib/sites"
import { useAgain } from "@/shared/again"
import { useMe } from "@/shared/me"

export function Profile() {
  const me = useMe()
  const [changing, setChanging] = useState(false)
  const change = useMutation({
    mutationFn: (r: PasswordRequest) => api("/api/me/password", r),
    onSuccess: () => setChanging(false), // closing the form clears it
  })
  const submit = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault()
    const v = new FormData(e.currentTarget)
    change.mutate({ current: String(v.get("current")), password: String(v.get("password")) })
  }
  const logout = useLogout()
  if (!me) return <></>
  const lp = levelProgress(me.xp)
  return (
    <>
      <div className="mb-4.5 flex flex-wrap items-center gap-4">
        <Avatar email={me.email} avatar={me.avatar} size={64} />
        <div className="min-w-0 flex-1">
          <h1 className="[overflow-wrap:anywhere]">{nameOf(me.email, me.name)}</h1>
          <p className="text-muted"><span className="[overflow-wrap:anywhere]">{me.email}</span> · {roleOfMe(me)}</p>
        </div>
      </div>
      <div className="grid grid-cols-[minmax(0,1fr)] items-start gap-4.5 lg:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
        <section className="panel" aria-labelledby="progress-title">
          <h2 id="progress-title" className="section-title mb-3">Progress</h2>
          <div className="flex items-baseline justify-between">
            <b className="text-title">Level {lp.level}</b>
            <span className="text-muted">{me.xp} XP</span>
          </div>
          <Bar className="mt-2" kind="xp" label="XP to the next Level" value={Math.max(Math.round(lp.pct), 2)} max={100} text={`${me.xp} of ${lp.next} XP`} />
          <p className="mt-1.5 text-small text-muted">{lp.next - me.xp} XP to Level {lp.level + 1}</p>
          <p className="mt-3 text-small text-muted">You can see your Level and XP here. The directory shows them to all Instructors and Admins, including Instructors outside your Classes. Only you can open your Portfolio.</p>
          <Link className="mt-3 inline-flex font-semibold text-accent underline" to="/learning">Portfolio</Link>
        </section>
        <div className="grid gap-4.5"><NameForm me={me} /><AvatarPicker me={me} /></div>
        <section className="panel lg:col-start-2 lg:row-start-1 lg:row-span-2" aria-labelledby="access-title">
          <h2 id="access-title" className="section-title mb-3">Access</h2>
          <ul className="grid gap-2">
            {me.ludusKey && <LudusKeyCard />}
            {keyKinds(me).length > 0 && <KeysCard kinds={keyKinds(me)} />}
            <li className="way flex-wrap">
              <span className="ic"><Lock aria-hidden /></span>
              <div className="min-w-[min(100%,12rem)] flex-1">
                <b id="password-title">Password</b>
                <p className="text-small text-muted">Changing it signs you out everywhere else.</p>
              </div>
              {!changing && <Button type="button" variant="edit" onClick={() => { change.reset(); setChanging(true) }}>Change password</Button>}
              {change.isSuccess && !changing && <p role="status" className="w-full text-small text-green">Password changed.</p>}
              {changing && (
                <form onSubmit={submit} className="grid w-full gap-1.5 pt-1 sm:grid-cols-2" aria-labelledby="password-title">
                  <div>
                    <Label htmlFor="current" className="mb-1.5 text-small font-semibold">Current password</Label>
                    <Input id="current" name="current" type="password" required autoComplete="current-password" />
                  </div>
                  <div>
                    <Label htmlFor="password" className="mb-1.5 text-small font-semibold">New password</Label>
                    <Input id="password" name="password" type="password" required minLength={12} autoComplete="new-password" aria-describedby="password-hint" />
                    <p id="password-hint" className="mt-1 text-small text-muted">At least 12 characters.</p>
                  </div>
                  {change.isError && <Note tone="bad" role="alert" className="sm:col-span-2">{change.error.message}</Note>}
                  <div className="flex gap-2 sm:col-span-2">
                    <Button type="submit" disabled={change.isPending}>Change password</Button>
                    <Button type="button" variant="plain" onClick={() => setChanging(false)}>Cancel</Button>
                  </div>
                </form>
              )}
            </li>
            <li className="way">
              <span className="ic"><LogOut aria-hidden /></span>
              <div className="min-w-[min(100%,12rem)] flex-1">
                <b>Sign out</b>
                <p className="text-small text-muted">Ends your session in this browser.</p>
              </div>
              <Button type="button" variant="normal" onClick={logout.start} disabled={logout.busy}>Sign out</Button>
              {logout.asks}
            </li>
          </ul>
        </section>
      </div>
      <p className="mt-6 text-small text-muted"><a href="/licenses.txt" className="underline">Open source notices</a></p>
    </>
  )
}

/** A staff member's own Ludus key, for testing content with the ludus CLI. Guildhall keeps no copy. */
function LudusKeyCard() {
  const key = useMutation({ mutationFn: () => api<LudusKey>("/api/me/ludus-key", {}) })
  const k = key.data
  const env = k && `export LUDUS_URL=${k.url} LUDUS_API_KEY='${k.apiKey}'`
  return (
    <li className="way flex-wrap">
        <span className="ic"><KeyRound aria-hidden /></span>
        <div className="min-w-[min(100%,12rem)] flex-1">
          <b id="ludus-key-title">Ludus key</b>
          <p id="ludus-key-about" className="text-small text-muted">
            Your own Ludus user, for the <span className="font-mono">ludus</span> CLI or the Ludus MCP server. Showing it makes a new key; the old one stops working.
            A key can read the answers of a graded Exam on your Ranges, so once you ask for one, this account can no longer sit such an Exam, even if no key appears.
          </p>
        </div>
        {!k && <Button type="button" variant="normal" disabled={key.isPending} onClick={() => key.mutate()} aria-describedby="ludus-key-about">Show my Ludus key</Button>}
      {key.isError && <Note tone="bad" role="alert" className="w-full">{key.error.message}</Note>}
      {k && env && (
        <div className="w-full">
          <p role="status" className="mb-2 text-green">A new key for the Ludus user <span className="font-mono">{k.userID}</span>. It is shown only now; Guildhall keeps no copy.</p>
          <Label htmlFor="ludus-key" className="mb-1.5 text-small font-semibold">Run this in your shell</Label>
          <textarea id="ludus-key" readOnly rows={4} value={env} onFocus={(e) => e.currentTarget.select()}
            className="input resize-none font-mono text-small break-all" />
          <div className="mt-2 flex flex-wrap items-center gap-2">
            <CopyButton text={env} />
            <span className="text-small text-muted">
              Then, for example, <span className="font-mono">ludus range list</span>. Create a Range with <span className="font-mono">ludus range create --range-number &lt;N&gt;</span>, choosing N as the Forge's authoring instructions say.
            </span>
          </div>
        </div>
      )}
    </li>
  )
}

/** The kinds of API key the person may make in the role they work in now. */
const keyKinds = (me: Me) => [...(isAuthor(me) ? ["forge"] : []), ...((me.viewAs ? ["owner", "admin"].includes(me.viewAs) : me.roles.includes("owner")) ? ["org", "org-edit"] : me.sites.includes("org") ? ["org-look"] : []), ...(me.isAdmin && (!me.viewAs || me.viewAs === "admin") ? ["settings"] : [])]

/** A person's API keys, which #keys in the address shows: for an AI agent or a script that works for them. */
function KeysCard({ kinds }: { kinds: string[] }) {
  const { hash } = useLocation()
  const qc = useQueryClient()
  const keys = useQuery({ queryKey: ["keys"], queryFn: () => api<Key[]>("/api/me/keys") })
  const [ending, setEnding] = useState<Key>()
  const make = useMakeKey()
  const revoke = useMutation({
    mutationFn: (k: Key) => api(`/api/me/keys/${k.id}/delete`, {}),
    onSuccess: (_, k) => { setEnding(undefined); if (make.data?.id === k.id) make.reset() },
    onSettled: () => qc.invalidateQueries({ queryKey: ["keys"] }),
  })
  const made = make.data
  return (
    <li id="keys" ref={(li) => { if (hash === "#keys") li?.scrollIntoView() }} className="way scroll-mt-16 flex-wrap">
      <span className="ic"><SquareTerminal aria-hidden /></span>
      <div className="min-w-[min(100%,12rem)] flex-1">
        <b id="keys-title">API keys</b>
        <p className="text-small text-muted">For an AI agent or a program that works for you, through the API or MCP. A key shows only once, when you make it.</p>
      </div>
      <div className="w-full">
        {keys.isError && <ReadError what="Your API keys" error={keys.error} onRetry={() => keys.refetch()} retrying={keys.isFetching} stale={!!keys.data} className="mb-2" />}
        {keys.isPending && <Loading what="your API keys" />}
        {made && <div className="mb-2"><MadeKey made={made} onHide={() => make.reset()} /></div>}
        {!!keys.data?.length && (
          <ul aria-label="API keys">
            {keys.data.map((k) => (
              <li key={k.id} className="flex flex-wrap items-center gap-x-3 gap-y-1 border-t border-line py-2">
                <div className="min-w-[min(100%,10rem)] flex-1">
                  <b className="[overflow-wrap:anywhere]">{k.name}</b> {Date.parse(k.expiresAt) < Date.now() && <Badge tone="bad">Expired</Badge>}
                  <p className="text-small text-muted">{OPENS[k.opens]?.name ?? k.opens} · until {day(k.expiresAt)} · {k.usedAt ? <>last used {minute(k.usedAt)}</> : "never used"}</p>
                </div>
                <Button type="button" size="sm" variant="danger" onClick={() => { revoke.reset(); setEnding(k) }}>Revoke<span className="sr-only"> {k.name}</span></Button>
              </li>
            ))}
          </ul>
        )}
        <form key={made?.id} className="flex flex-wrap items-end gap-2.5 border-t border-line pt-2.5" aria-labelledby="keys-title" onSubmit={(e) => { e.preventDefault(); make.mutate(Object.fromEntries(new FormData(e.currentTarget))) }}>
          <KeyFor kinds={kinds} />
          <KeyFields />
          <Button type="submit" variant="add" disabled={make.isPending}><Plus aria-hidden /> Make a key</Button>
        </form>
        {make.isError && <Note tone="bad" role="alert" className="mt-2">{make.error.message}</Note>}
      </div>
      {ending && (
        <ConfirmWindow title={`Revoke ${ending.name}?`} action="Revoke key" busy={revoke.isPending} onConfirm={() => revoke.mutate(ending)} onCancel={() => setEnding(undefined)}>
          <p>What uses it is refused from now on. What it made stays.</p>
          {revoke.isError && <p role="alert" className="mt-2 text-danger">{revoke.error.message}</p>}
        </ConfirmWindow>
      )}
    </li>
  )
}

/** The name the person goes by, wherever somebody is named. */
function NameForm({ me }: { me: Me }) {
  const again = useAgain()
  const save = useMutation({ mutationFn: (name: string) => api("/api/me/name", { name } satisfies NameRequest), onSuccess: again })
  return (
    <section className="panel" aria-labelledby="name-title">
      <h2 id="name-title" className="section-title mb-3">Name</h2>
      <form onSubmit={(e) => { e.preventDefault(); save.mutate(String(new FormData(e.currentTarget).get("name")).trim()) }}>
        <Label htmlFor="name" className="mb-1.5 text-small font-semibold">What people see <span className="font-normal text-muted">(optional)</span></Label>
        <div className="flex flex-wrap gap-2"><Input id="name" name="name" maxLength={80} autoComplete="name" defaultValue={me.name} placeholder={me.email.split("@")[0]} aria-describedby="name-hint" className="min-w-40 flex-1" /><Button type="submit" variant="normal" disabled={save.isPending}>Save name</Button></div>
        <p id="name-hint" className="mt-1 text-small text-muted">Without one, it is the first part of your email. Your email stays in records of who decided something.</p>
        {save.isSuccess && <p role="status" className="mt-1.5 text-small text-green">Name saved.</p>}
        {save.isError && <Note tone="bad" role="alert" className="mt-2">{save.error.message}</Note>}
      </form>
    </section>
  )
}

/** The avatar the person shows everywhere: one of the pixel avatars, picked here. */
function AvatarPicker({ me }: { me: Me }) {
  const qc = useQueryClient()
  const current = avatarOf(me.email, me.avatar)
  const [open, setOpen] = useState(false)
  const pick = useMutation({
    mutationFn: (avatar: string) => api("/api/me/avatar", { avatar } satisfies AvatarRequest),
    onSuccess: () => { qc.invalidateQueries({ queryKey: ["me"] }); qc.invalidateQueries({ queryKey: ["people"] }) },
  })
  return (
    <section className="panel" aria-labelledby="avatar-title">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 id="avatar-title" className="section-title">Avatar</h2>
        <Button variant="normal" size="sm" aria-expanded={open} onClick={() => setOpen(!open)}>{open ? "Hide avatars" : "Choose avatar"}</Button>
      </div>
      {open && (<>
        <div role="group" aria-label="Your avatar" className="mt-3 grid grid-cols-[repeat(auto-fill,minmax(5.25rem,1fr))] gap-2">
          {AVATARS.map((a) => (
            <button key={a} type="button" aria-pressed={current === a} disabled={pick.isPending} onClick={() => pick.mutate(a)} title={label(a)}
              className="grid justify-items-center gap-1 rounded-md border p-1.5 text-count text-muted hover:border-border aria-pressed:border-accent aria-pressed:bg-active aria-pressed:text-ink">
              <img src={`/art/avatars/${a}.png`} alt="" width={32} height={32} className="pixelated size-10" />
              <span className="w-full truncate text-center">{label(a)}</span>
            </button>
          ))}
        </div>
        {pick.isError && <Note tone="bad" role="alert" className="mt-2">{pick.error.message}</Note>}
      </>)}
    </section>
  )
}

/** grim-reaper reads Grim reaper. */
const label = (a: string) => a[0].toUpperCase() + a.slice(1).replace(/-/g, " ")
