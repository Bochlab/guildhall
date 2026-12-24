import { AlertTriangle, Check, CircleAlert, CircleCheck, Copy, Eye, Info, RefreshCw, XCircle, type LucideIcon } from "lucide-react"
import { type UseQueryResult, useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { cloneElement, lazy, Suspense, useState, type ComponentProps, type ReactElement, type ReactNode } from "react"
import { api } from "@/api/client"
import type { SetupStatus } from "@/api/types"
import { minute } from "@/lib/format"
import { dropUnsaved, unsavedTitles } from "@/lib/unsaved"

const SignOut = lazy(() => import("@/shared/SignOut"))

/** A button, or with asChild the link inside it drawn as one. The primary one is the page's next step: there is one. */
export function Button({ variant = "primary", size, asChild, className = "", children, ...props }: ComponentProps<"button"> & {
  variant?: "primary" | "normal" | "plain" | "danger"; size?: "sm" | "icon" | "icon-sm"; asChild?: boolean
}) {
  const look = `btn ${variant} ${size?.replace("-", " ") ?? ""} ${className}`
  if (asChild) return cloneElement(children as ReactElement<{ className?: string }>, { ...props, className: look })
  return <button className={look} {...props}>{children}</button>
}

export const Input = ({ className = "", ...props }: ComponentProps<"input">) => <input className={`input ${className}`} {...props} />

export const Label = ({ className = "", ...props }: ComponentProps<"label">) => <label className={`flex items-center gap-2 text-ui font-semibold ${className}`} {...props} />

/** The page heading: title, one line under it, and an optional action on the right. */
export function PageHeader({ title, line, children }: { title: ReactNode; line?: ReactNode; children?: ReactNode }) {
  return (
    <div className="mb-4.5 flex flex-wrap items-end gap-3.5">
      <div className="min-w-0 flex-[1_1_16rem]">
        <h1>{title}</h1>
        {line && <p className="mt-0.5 text-muted">{line}</p>}
      </div>
      {children}
    </div>
  )
}

/** A Rank as its diamond gem. */
export function RankGem({ rank, small, decorative }: { rank: string; small?: boolean; decorative?: boolean }) {
  if (!rank) return null
  const label = decorative ? { "aria-hidden": true } : { role: "img", "aria-label": `Rank ${rank}` }
  return (
    <span className={`rank rk-${rank === "S+" ? "SP" : rank}${small ? " sm" : ""}`} {...label} title={`Rank ${rank}`}>
      <b aria-hidden>{rank}</b>
    </span>
  )
}

/** The Rank filter: All, then one gem per Rank with its count. */
export function RankFilter({ ranks, counts, total, value, onChange }: { ranks: string[]; counts: Record<string, number>; total: number; value: string; onChange: (r: string) => void }) {
  return (
    <div role="group" aria-label="Rank" className="flex flex-wrap items-center gap-1.5">
      <span className="tb-label" aria-hidden>Rank</span>
      <button type="button" className="chip" aria-pressed={value === "all"} onClick={() => onChange("all")}>
        All<span className="n">{total}</span>
      </button>
      {ranks.map((r) => (
        <button key={r} type="button" className="chip rchip" aria-pressed={value === r} disabled={!counts[r] && value !== r} onClick={() => onChange(r)}>
          <RankGem rank={r} small />
          <span className="n">{counts[r] ?? 0}</span>
        </button>
      ))}
    </div>
  )
}

export const LABEL: Record<string, string> = { all: "All", candidate: "In review", approved: "Approved", retired: "Retired", replaced: "Replaced" }

/** The status filter chips, each with its count. */
export function StatusChips<S extends string>({ statuses, counts, value, onChange }: { statuses: readonly S[]; counts: Record<S, number>; value: S; onChange: (s: S) => void }) {
  return (
    <div role="group" aria-label="Status" className="flex flex-wrap gap-1.5">
      {statuses.map((s) => (
        <button key={s} type="button" className="chip" aria-pressed={value === s} onClick={() => onChange(s)}>
          {LABEL[s]}<span className="n">{counts[s]}</span>
        </button>
      ))}
    </div>
  )
}

const TONE: Record<string, Tone> = { candidate: "warn", approved: "ok", retired: "dim", replaced: "dim" }

/** A Blueprint's or Dependency's status. */
export function StatusBadge({ status }: { status: string }) {
  const sym = status === "approved" ? <Check aria-hidden /> : status === "candidate" ? <span aria-hidden>◆</span> : <span aria-hidden>-</span>
  return <Badge tone={TONE[status] ?? "dim"}>{sym}<span>{LABEL[status]}</span></Badge>
}

export type Tone = "ok" | "warn" | "bad" | "dim" | "info"
export function Badge({ tone, children }: { tone: Tone; children: ReactNode }) {
  return <span className={`bdg ${tone}`}>{children}</span>
}

const NOTE_ICON: Record<string, LucideIcon> = { warn: AlertTriangle, bad: XCircle, ok: CircleCheck, info: Info }

/** A warning, error, or confirmation in place. */
export function Note({ tone, children, role, className = "", id }: { tone: "warn" | "bad" | "ok" | "info"; children: ReactNode; role?: "alert" | "status"; className?: string; id?: string }) {
  const Icon = NOTE_ICON[tone]
  return (
    <div id={id} role={role} className={`note ${tone} ${className}`}>
      <Icon aria-hidden />
      <div className="min-w-0">{children}</div>
    </div>
  )
}

/**
 * A read that failed, named, with one Retry: the one pattern for every failed read (never an empty state). stale says
 * what still shows is as it was last read, so the page keeps it beside the failure.
 */
export function ReadError({ what, error, onRetry, retrying, stale, className = "" }: {
  what: string; error: Error | null; onRetry: () => void; retrying?: boolean; stale?: boolean; className?: string
}) {
  return (
    <Note tone={stale ? "warn" : "bad"} role="alert" className={className}>
      <p>
        {stale ? `${what} could not be read again just now, so what shows is as it was last read.` : `${what} could not be loaded.`}
        {error?.message && <span className="text-muted"> {error.message}</span>}
      </p>
      {/* type="button": a Retry inside a form only reads again, never submits it. */}
      <Button type="button" variant="normal" size="sm" className="mt-1.5" disabled={retrying} onClick={onRetry}>
        <RefreshCw aria-hidden /> {retrying ? "Retrying..." : "Retry"}<span className="sr-only"> {what}</span>
      </Button>
    </Note>
  )
}

/** A read still on its way, named, so it never looks empty or blank. */
export function Loading({ what, className = "" }: { what: string; className?: string }) {
  return <p role="status" className={`text-small text-muted ${className}`}>Loading {what}...</p>
}

/** Feedback for a query whose dependent controls wait for a successful read. */
export function ReadState({ query, what, stale = query.data !== undefined }: { query: UseQueryResult<unknown>; what: string; stale?: boolean }) {
  if (query.isPending) return <Loading what={what} className="mb-4" />
  if (query.isError) return <ReadError what={"The " + what} error={query.error} onRetry={() => query.refetch()} retrying={query.isFetching} stale={stale} className="mb-4" />
  return null
}

/** An empty page: pixel art, what is missing, and what to do about it. small: a list on a page with more on it says it in one line. */
export function EmptyState({ art, title, children, action, small }: { art?: string; title: string; children?: ReactNode; action?: ReactNode; small?: boolean }) {
  if (small) return <div className="panel none"><div><b className="text-ink">{title}</b>{children && <span className="block text-small">{children}</span>}</div>{action}</div>
  return (
    <div className="panel px-10 py-10 text-center text-muted">
      {art ? (
        <img src={art} alt="" width={96} height={96} className="pixelated mx-auto mb-2 size-24"
          onError={(e) => { e.currentTarget.style.visibility = "hidden" }} />
      ) : (
        <CircleAlert className="mx-auto mb-2 size-8 text-muted" aria-hidden />
      )}
      <b className="mb-1 block text-body text-ink">{title}</b>
      {children && <div className="mx-auto max-w-[520px] text-small">{children}</div>}
      {action && <div className="mt-3.5 flex flex-wrap justify-center gap-2">{action}</div>}
    </div>
  )
}

/** One health line: state icon, name, and a short value on the right. */
export function CheckRow({ state, name, value, children }: { state: "ok" | "warn" | "fail"; name: string; value?: ReactNode; children?: ReactNode }) {
  const Icon = state === "ok" ? Check : state === "warn" ? AlertTriangle : XCircle
  const color = state === "ok" ? "text-green" : state === "warn" ? "text-gold" : "text-danger"
  return (
    <li className="flex-wrap">
      <Icon className={`size-4 flex-none ${color}`} aria-label={state === "ok" ? "OK" : state === "warn" ? "Warning" : "Failed"} />
      <span>{name}</span>
      {value !== undefined && <span className="v">{value}</span>}
      {children && <div className="w-full pl-6.5 text-small text-muted has-[>.sr-only]:sr-only">{children}</div>}
    </li>
  )
}

/** A copy button that says so once it has copied. */
export function CopyButton({ text, label = "Copy", className = "" }: { text: string; label?: string; className?: string }) {
  const [done, setDone] = useState("")
  return (
    <Button type="button" variant="normal" size="sm" className={className}
      onClick={() => copy(text).then((ok) => { setDone(ok ? "Copied" : "Copy failed"); setTimeout(() => setDone(""), 1600) })}>
      {done === "Copied" ? <Check aria-hidden /> : <Copy aria-hidden />} <span aria-live="polite">{done || label}</span>
    </Button>
  )
}

/** copy puts text on the clipboard. Plain http has no Clipboard API, so it falls back to the older copy command. */
async function copy(text: string) {
  try {
    await navigator.clipboard.writeText(text)
    return true
  } catch {
    const t = document.createElement("textarea")
    t.value = text
    t.style.position = "fixed"
    t.style.opacity = "0"
    document.body.append(t)
    t.select()
    const ok = document.execCommand("copy")
    t.remove()
    return ok
  }
}

/** Every avatar a person may pick, by the name of its file in public/art/avatars. */
export const AVATARS = [
  "knight", "wizard", "vampire", "werewolf", "ghost", "grim-reaper", "witch", "necromancer", "ninja", "samurai",
  "brawler", "pirate", "viking", "dwarf", "elf-ranger", "robot", "hacker", "astronaut", "alien", "zombie",
]
/** The first eight: picked from a person's email until they choose, as they always were. */
const DEFAULT_AVATARS = ["vampire", "werewolf", "brawler", "wizard", "knight", "robot", "ninja", "ghost"]

/** The avatar file a person shows: their pick, else one picked from their email so it stays the same. */
export function avatarOf(email: string, avatar?: string) {
  if (avatar) return avatar
  let h = 0
  for (const c of email) h = (h * 31 + c.charCodeAt(0)) >>> 0
  return DEFAULT_AVATARS[h % DEFAULT_AVATARS.length]
}

/** A person's pixel avatar: their pick, else one from their email; their initial if the art fails to load. */
export function Avatar({ email, avatar, size = 34 }: { email: string; avatar?: string; size?: number }) {
  const [failed, setFailed] = useState(false)
  return (
    <span className="grid flex-none place-items-center overflow-hidden rounded-md border border-border bg-control p-0.5" style={{ width: size, height: size }} aria-hidden>
      {failed ? (
        <span className="text-ui font-bold">{email[0]?.toUpperCase()}</span>
      ) : (
        <img src={`/art/avatars/${avatarOf(email, avatar)}.png`} alt="" className="pixelated size-full" onError={() => setFailed(true)} />
      )}
    </span>
  )
}

/** Shows what few need of a whole list, such as the details of Checks that pass. */
export function ShowToo({ on, set, children }: { on: boolean; set: (on: boolean) => void; children: ReactNode }) {
  return <label className="inline-flex items-center gap-2 py-1.5 text-small"><input type="checkbox" className="size-4" checked={on} onChange={(e) => set(e.target.checked)} /> {children}</label>
}

/** A long ID or digest: its first characters, and at a press all of it as text to select. */
export function LongId({ id, what, keep = 12 }: { id: string; what: string; keep?: number }) {
  const [all, setAll] = useState(false)
  if (id.length <= keep) return <span className="font-mono">{id}</span>
  return (
    <span className="relative z-1 [overflow-wrap:anywhere]">
      {all && <span className="font-mono text-ink">{id} </span>}
      <button type="button" aria-expanded={all} onClick={() => setAll(!all)} className={`underline decoration-dotted underline-offset-4 hover:text-ink ${all ? "" : "font-mono"}`}>
        {all ? "Less" : id.slice(0, keep) + "..."}<span className="sr-only">, {what}</span>
      </button>
    </span>
  )
}

/** The name a person goes by here: their email before the @. */
export const nameOf = (email: string) => email.split("@")[0]

/** A person's role in words. An Author may be an Instructor too; an Admin may do both. */
export const roleOf = (p: { isAdmin: boolean; isInstructor: boolean; isAuthor: boolean }) =>
  p.isAdmin ? "Admin" : [p.isInstructor && "Instructor", p.isAuthor && "Author"].filter(Boolean).join(" and ") || "Learner"

type Version = { id: number; version: string | number; status: string; submittedAt: string; submittedBy: string }

/** The versions of one Blueprint or Course, newest first, in its drawer: each opens there as it was recorded, so
 * the list itself shows the Blueprint or Course once. Nothing when there is only the one shown. */
export function Versions({ versions, current, onOpen, detail }: { versions: Version[]; current: number; onOpen: (id: number) => void; detail?: (id: number) => string }) {
  if (versions.length < 2) return null
  return (
    <section aria-labelledby="versions-title" className="mb-4 rounded-md border border-line bg-control px-3 py-2">
      <h2 id="versions-title" className="section-title mb-1.5">Versions</h2>
      <ul aria-label="Versions" className="grid gap-1">
        {versions.map((v) => (
          <li key={v.id} className="flex flex-wrap items-center gap-x-2 gap-y-0.5 border-b border-line pb-1 text-small last:border-0 last:pb-0">
            <span className="w-16">v{v.version}</span>
            <StatusBadge status={v.status} />
            <span className="order-last min-w-0 basis-full text-small text-muted [overflow-wrap:anywhere]">
              {minute(v.submittedAt)} · {v.submittedBy || "unknown"}{detail && ` · ${detail(v.id)}`}
            </span>
            {v.id === current
              ? <span className="ml-auto px-2 text-small text-accent">Showing</span>
              : <Button size="sm" variant="plain" className="ml-auto" onClick={() => onOpen(v.id)}><Eye aria-hidden /> Open<span className="sr-only"> v{v.version}</span></Button>}
          </li>
        ))}
      </ul>
    </section>
  )
}

/** The warning every page shows while GUILDHALL_URL is plain http://. */
export function PlainHTTPBanner() {
  const setup = useQuery({ queryKey: ["setup"], queryFn: () => api<SetupStatus>("/api/setup") })
  if (!setup.data?.plainHTTP) return null
  return (
    <p role="alert" className="border-b border-danger bg-panel px-4 py-2 text-center text-small text-ink">
      GUILDHALL_URL is plain http://, so browsers will not keep the login and passwords cross the network unencrypted. Serve Guildhall over HTTPS: see the install guide.
    </p>
  )
}

/** Logs out of Guildhall in this browser, and asks first when that drops unsaved work: asks is the window to draw. */
export function useLogout() {
  const qc = useQueryClient()
  const [titles, setTitles] = useState<string[]>([])
  const out = useMutation({
    mutationFn: () => api("/api/logout", {}),
    onSuccess: () => {
      // A whole new page at the plain login: nothing read, no page to come back to and no launch is left for the
      // next person. Only a lost session (expiry) names the page to return to.
      qc.clear()
      dropUnsaved()
      window.location.replace("/login")
    },
  })
  return {
    busy: out.isPending,
    start: () => { const t = unsavedTitles(); if (t.length) { out.reset(); setTitles(t) } else out.mutate() },
    asks: titles.length > 0 && <Suspense><SignOut titles={titles} busy={out.isPending || out.isSuccess} error={out.error?.message} onConfirm={() => out.mutate()} onCancel={() => setTitles([])} /></Suspense>,
  }
}
