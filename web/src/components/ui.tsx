import { AlertTriangle, CircleAlert, CircleCheck, Info, RefreshCw, XCircle, type LucideIcon } from "lucide-react"
import { type UseQueryResult, useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { cloneElement, lazy, Suspense, useState, type ComponentProps, type ReactElement, type ReactNode } from "react"
import { api, ApiError } from "@/api/client"
import type { SetupStatus } from "@/api/types"
import { type BarKind, barTone } from "@/lib/bar"
import { dropUnsaved, unsavedTitles } from "@/lib/unsaved"

const SignOut = lazy(() => import("@/shared/SignOut"))

/** A button, or with asChild the link inside it drawn as one. The primary one is the page's next step: there is one. What
 * adds something is green (add), what changes it is gold (edit), and what ends it or takes it away is red (danger), each with
 * its word. look.test.ts holds the buttons to that. */
export function Button({ variant = "primary", size, asChild, className = "", children, ...props }: ComponentProps<"button"> & {
  variant?: "primary" | "normal" | "plain" | "add" | "edit" | "danger"; size?: "sm" | "icon" | "icon-sm"; asChild?: boolean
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

/** How far something is, as a bar: the one part that draws it. kind says what a full one means (lib/bar.ts). The number stands
 * beside it in words, as the color says nothing alone. Without a value it only says that something is at work. */
export function Bar({ label, value, max, kind = "done", text, className = "" }: { label: string; value?: number; max: number; kind?: BarKind; text?: string; className?: string }) {
  if (value === undefined) return <progress className={`prog ${kind} ${className}`} aria-label={label} aria-valuetext={text} />
  return (
    <span className={`prog ${kind} ${className}`} data-tone={barTone(kind, value, max)} role="progressbar" aria-label={label} aria-valuenow={value} aria-valuemin={0} aria-valuemax={max} aria-valuetext={text}>
      <i style={{ width: `${max > 0 ? Math.min(100, (100 * value) / max) : 0}%` }} />
    </span>
  )
}

/** A Rank as its diamond gem. */
export function RankGem({ rank, small, decorative }: { rank: string; small?: boolean; decorative?: boolean }) {
  if (!rank) return null
  const label = decorative ? { "aria-hidden": true } : { role: "img", "aria-label": `Rank ${rank}` }
  return (
    <span className={`rank rk-${rank === "S+" ? "SP" : rank}${small ? " sm" : ""}`} {...label} title={`Rank ${rank}. Ranks run from E, the easiest, to S+, the hardest`}>
      <b aria-hidden>{rank}</b>
    </span>
  )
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
 * what still shows is as it was last read, so the page keeps it beside the failure. After a login ran out no Retry works,
 * and the page says so once (LoginEnded).
 */
export function ReadError({ what, error, onRetry, retrying, stale, className = "" }: {
  what: string; error: Error | null; onRetry: () => void; retrying?: boolean; stale?: boolean; className?: string
}) {
  // Whoever pressed Retry hears how that went. What the page reads again by itself is not said each time.
  const [pressed, setPressed] = useState<"reading" | "failed">()
  const [was, setWas] = useState(retrying)
  if (was !== retrying) {
    setWas(retrying)
    if (!retrying && pressed === "reading") setPressed("failed")
  }
  const says = stale ? `${what} could not be read again just now, so what shows is as it was last read.` : `${what} could not be loaded.`
  if (error instanceof ApiError && error.status === 401) return <Note tone="warn" className={className}>{says}</Note>
  return (
    <Note tone={stale ? "warn" : "bad"} className={className}>
      <p role="alert">
        {says}
        {error?.message && <span className="text-muted"> {error.message}</span>}
      </p>
      {/* type="button": a Retry inside a form only reads again, never submits it. A disabled button would lose the keyboard's
          focus, and in the alert its text would have the whole message read out again. */}
      <Button type="button" variant="normal" size="sm" className="mt-1.5" aria-disabled={retrying} onClick={() => { if (!retrying) { setPressed("reading"); onRetry() } }}>
        <RefreshCw aria-hidden /> {retrying ? "Retrying..." : "Retry"}<span className="sr-only"> {what}</span>
      </Button>
      <span role="status" className="sr-only">{pressed === "reading" ? "Reading it again." : pressed === "failed" ? "It failed again." : ""}</span>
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

/** Every avatar a person may pick, by the name of its file in public/art/avatars. */
export const AVATARS = [
  "knight", "wizard", "vampire", "werewolf", "ghost", "grim-reaper", "witch", "necromancer", "ninja", "samurai",
  "brawler", "pirate", "viking", "dwarf", "elf-ranger", "robot", "hacker", "astronaut", "alien", "zombie",
]
/** The first eight: picked from a person's email until they choose, as they always were. */
const DEFAULT_AVATARS = ["vampire", "werewolf", "brawler", "wizard", "knight", "robot", "ninja", "ghost"]

/** The avatar file a person shows: their pick, else one picked from their email so it stays the same.
 * A Scoreboard has no address to pick by, so the server does the same there (catalog/scoreboard.go). */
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

export { nameOf } from "@/lib/names"

/** A person's role in words. An Author may be an Instructor too; an Admin may do both. */
export const roleOf = (p: { isAdmin: boolean; isInstructor: boolean; isAuthor: boolean }) =>
  p.isAdmin ? "Admin" : [p.isInstructor && "Instructor", p.isAuthor && "Author"].filter(Boolean).join(" and ") || "Learner"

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
