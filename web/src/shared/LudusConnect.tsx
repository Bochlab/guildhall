import { useMutation, useQueryClient } from "@tanstack/react-query"
import { ArrowLeft, KeyRound, Plug, Trash2 } from "lucide-react"
import { useEffect, useRef, useState, type FormEvent, type ReactNode, type Ref } from "react"
import { ApiError, api } from "@/api/client"
import type { LudusConnectRequest, LudusEndpointRequest, LudusLink, LudusLookRequest, LudusOther, LudusSeen } from "@/api/types"
import { CopyButton } from "@/components/more"
import { Button, Note } from "@/components/ui"
import { plural } from "@/lib/course"
import { isoDay } from "@/lib/format"
import { FormField } from "./Form"

/** Prints the fingerprint of the certificate Ludus serves, on the Ludus server itself (docs/ludus.md). */
const FINGERPRINT_COMMAND = "openssl s_client -connect 127.0.0.1:8080 </dev/null 2>/dev/null | openssl x509 -noout -fingerprint -sha256"

export function FingerprintCommand() {
  return (
    <span className="mt-1.5 flex items-center gap-2">
      <code className="min-w-0 flex-1 rounded border bg-control px-2 py-1 font-mono text-small [overflow-wrap:anywhere] text-ink">{FINGERPRINT_COMMAND}</code>
      <CopyButton text={FINGERPRINT_COMMAND} />
    </span>
  )
}

/**
 * A SHA-256 fingerprint as openssl prints it, in groups of four bytes that never break: two to a row, or four where
 * wide says there is room. Read or copied as text it is openssl's own.
 */
export function Fingerprint({ of, wide }: { of: string; wide?: boolean }) {
  return (
    <span className={`block max-w-[27ch] font-mono text-small ${wide ? "sm:max-w-[53ch]" : ""}`}>
      {(of.match(/.{1,12}/g) ?? []).map((g, i) => <span key={i} className="mr-[1ch] inline-block whitespace-nowrap">{g}</span>)}
    </span>
  )
}

/** What an Admin types to give up the Ludus server Guildhall's Ranges are on (oldServerGone in internal/server/ludus.go). */
const OLD_SERVER_GONE = "the old server is gone"

/**
 * Enters the Ludus URL and key. Guildhall first shows the server's certificate and gets the key only once the Admin
 * confirmed that; a certificate confirmed before is not asked about again. Another server than Guildhall's Ranges are on is
 * refused, and the Admin may then say that the old one is gone.
 */
export function LudusConnect({ link, onDone, onCancel, intro }: { link: LudusLink; onDone: () => void; onCancel?: () => void; intro?: ReactNode }) {
  const qc = useQueryClient()
  const [entered, setEntered] = useState({ url: link.url, apiKey: "" })
  const [seen, setSeen] = useState<LudusSeen>()
  const [other, setOther] = useState<{ server: LudusSeen; old: LudusOther }>()
  const connect = useMutation({
    mutationFn: ({ server, apiKey, gone = "", anyway = false }: { server: LudusSeen; apiKey: string; gone?: string; anyway?: boolean }) =>
      api("/api/ludus", { url: server.url, apiKey, fingerprint: server.fingerprint, oldServerGone: gone, anyway } satisfies LudusConnectRequest),
    onSuccess: () => { qc.invalidateQueries(); onDone() },
    onError: (e, { server }) => {
      setSeen(undefined) // back to the fields, which say why
      setOther(e instanceof ApiError && e.code === "other_server" ? { server, old: e.body as LudusOther } : undefined)
    },
  })
  const look = useMutation({
    mutationFn: (v: { url: string; apiKey: string }) => api<LudusSeen>("/api/ludus/look", { url: v.url } satisfies LudusLookRequest),
    onSuccess: (server, v) => {
      if (server.known) connect.mutate({ server, apiKey: v.apiKey })
      else setSeen(server)
    },
  })
  const submit = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault()
    const f = new FormData(e.currentTarget)
    const v = { url: String(f.get("url") ?? ""), apiKey: String(f.get("apiKey") ?? "") }
    setEntered(v)
    connect.reset()
    look.mutate(v)
  }
  // Each step takes the focus when it replaces another, so its question is read out and the keyboard stays with it.
  const step = other ? "other" : seen ? "certificate" : "form"
  const shown = useRef(step)
  const heading = useRef<HTMLHeadingElement>(null)
  const form = useRef<HTMLFormElement>(null)
  useEffect(() => {
    if (shown.current === step) return
    shown.current = step
    if (step === "form") form.current?.querySelector<HTMLInputElement>(link.keyFromEnv ? "input[name=url]" : "input[name=apiKey]")?.focus()
    else heading.current?.focus()
  }, [step, link.keyFromEnv])
  const busy = look.isPending || connect.isPending
  if (other)
    return <OtherServer heading={heading} old={other.old} busy={busy} onBack={() => { connect.reset(); setOther(undefined) }}
      onGone={(gone) => connect.mutate({ server: other.server, apiKey: entered.apiKey, gone, anyway: other.old.answers })} />
  if (seen) {
    // A renewal a public CA vouches for is no surprise; any other new certificate at the same address is.
    const changed = !seen.public && !!link.fingerprint && link.url === seen.url && link.fingerprint !== seen.fingerprint
    // The primary button comes first, and is the safe answer when the certificate changed.
    const kind = (primary: boolean) => (primary ? { className: "h-11" } : { variant: "normal" as const })
    const send = (
      <Button {...kind(!changed)} disabled={busy} onClick={() => connect.mutate({ server: seen, apiKey: entered.apiKey })}>
        <KeyRound aria-hidden /> {connect.isPending ? "Connecting..." : "It matches, send the key"}
      </Button>
    )
    const back = (
      <Button {...kind(changed)} disabled={busy} onClick={() => setSeen(undefined)}>
        <ArrowLeft aria-hidden /> {changed ? "Go back, send nothing" : "It does not match"}
      </Button>
    )
    return (
      <section aria-labelledby="cert-h" className="mt-1 grid gap-3 text-small">
        <h2 id="cert-h" ref={heading} tabIndex={-1} className="font-semibold">{changed ? "The certificate changed. Is this still your Ludus server?" : "Is this your Ludus server?"}</h2>
        {changed && (
          <Note tone="bad">
            It is not the one an Admin confirmed for {seen.url}. That is expected only if someone reinstalled Ludus or renewed its certificate. Otherwise something else may be answering, and would get the admin key.
          </Note>
        )}
        <p className="text-small text-muted">
          {seen.url} showed this certificate. The key was not sent yet. {seen.public
            ? "A public CA vouches for it, so the server owns that name. Check that the name is right."
            : "Run this on the Ludus server itself, in its console or over SSH, and compare all 32 pairs with the fingerprint below:"}
        </p>
        {!seen.public && <FingerprintCommand />}
        <dl className="grid gap-2 rounded-md border bg-control p-2.5 font-mono text-small [overflow-wrap:anywhere] [&_dt]:font-sans [&_dt]:text-small [&_dt]:text-muted">
          <div><dt>{changed ? "New SHA-256 fingerprint" : "SHA-256 fingerprint"}</dt><dd className="text-accent"><Fingerprint of={seen.fingerprint} /></dd></div>
          {changed && <div><dt>Confirmed before</dt><dd><Fingerprint of={link.fingerprint} /></dd></div>}
          <div><dt>Names</dt><dd>{seen.names.join(", ") || "none"}</dd></div>
          <div><dt>Issued by</dt><dd>{seen.issuer}</dd></div>
          <div><dt>Valid until (year-month-day)</dt><dd><time dateTime={seen.expires}>{isoDay(seen.expires)}</time></dd></div>
        </dl>
        {changed ? <>{back}{send}</> : <>{send}{back}</>}
      </section>
    )
  }
  const error = connect.error ?? look.error
  return (
    <form ref={form} onSubmit={submit}>
      {intro}
      <FormField name="url" label="Ludus URL" defaultValue={entered.url} readOnly={link.urlFromEnv} autoComplete="off" placeholder="https://ludus.example.internal:8080"
        hint={link.urlFromEnv ? "Set by LUDUS_URL in Guildhall's environment, which wins over this page." : "Its API address, on port 8080."} />
      {link.keyFromEnv ? (
        <p className="mt-3.5 text-small text-muted">The API key is set by <span className="font-mono">LUDUS_API_KEY</span> in Guildhall's environment, which wins over this page.</p>
      ) : (
        <FormField name="apiKey" label="Admin API key" type="password" defaultValue={entered.apiKey} autoComplete="off" hint="Of a Ludus admin user that is Guildhall's alone. It is kept encrypted and never shown again." />
      )}
      {error && <Note tone="bad" role="alert" className="mt-3">{error.message}</Note>}
      <Button type="submit" disabled={busy} className="mt-5 h-11 w-full"><Plug aria-hidden /> {busy ? "Asking Ludus..." : "Check the server"}</Button>
      {onCancel && <Button type="button" variant="normal" className="mt-2.5 w-full" disabled={busy} onClick={onCancel}>Cancel</Button>}
    </form>
  )
}

/** Another Ludus server than Guildhall's Ranges are on: what giving the old one up takes, and the words that do it. */
export function OtherServer({ heading, old, busy, onBack, onGone }: {
  heading?: Ref<HTMLHeadingElement>; old: LudusOther; busy: boolean; onBack: () => void; onGone: (typed: string) => void
}) {
  const [typed, setTyped] = useState("")
  const sure = typed.trim().toLowerCase() === OLD_SERVER_GONE
  const give = (
    <form className="grid gap-3" onSubmit={(e) => { e.preventDefault(); if (sure) onGone(typed) }}>
      <ul className="list-disc space-y-1 pl-4.5 text-small text-muted">
        <li>Guildhall forgets {plural(old.ranges, "Range")} there. It asks no Ludus server to remove them.</li>
        {old.attempts > 0 && <li>{plural(old.attempts, "Submit")} there {old.attempts === 1 ? "waits" : "wait"} for a grade that cannot come. A waiting Exam Submit is given back and does not count.</li>}
        <li>Everyone gets a new Ludus user on the new server at their next launch, also people an Admin linked to one.</li>
        <li>Roles and templates are installed again.</li>
      </ul>
      <FormField name="oldServerGone" label={`To confirm, type: ${OLD_SERVER_GONE}`} autoComplete="off" onChange={(e) => setTyped(e.target.value)} />
      <Button type="submit" variant="danger" disabled={busy || !sure}><Trash2 aria-hidden /> {busy ? "Moving..." : "The old server is gone"}</Button>
      <p role="status" className="text-small text-muted">{busy ? "Guildhall lets the work under way end first. This can take a minute." : ""}</p>
    </form>
  )
  return (
    <section aria-labelledby="other-h" className="mt-1 grid gap-3 text-small">
      <h2 id="other-h" ref={heading} tabIndex={-1} className="font-semibold">This is not the server Guildhall's Ranges are on</h2>
      <p>
        {plural(old.ranges, "Range")} of Guildhall's {old.ranges === 1 ? "is" : "are"} on the Ludus server{old.oldURL && <> last found at <span className="font-mono text-small [overflow-wrap:anywhere]">{old.oldURL}</span></>}.
        Nothing has changed yet.
      </p>
      {old.answers ? (
        <>
          <Note tone="warn"><b>A Ludus server still answers there.</b> Go back to it and destroy the Ranges first. If you give it up now they keep running there, and Guildhall cannot remove them any more.</Note>
          <Button type="button" className="h-11" disabled={busy} onClick={onBack}><ArrowLeft aria-hidden /> Keep the old server</Button>
          <details className="rounded-md border bg-control px-3 py-2">
            <summary className="cursor-pointer text-small text-muted">Give the old server up all the same</summary>
            <div className="mt-2.5">{give}</div>
          </details>
        </>
      ) : (
        <>
          {old.here
            ? <Note tone="warn"><b>A server answers at that address, but it is not the one Guildhall used.</b> If Ludus was reinstalled there, or the old server is gone for good, give the old one up:</Note>
            : <Note tone="warn"><b>The old server did not answer just now.</b> That does not say it is gone. If it is only down, go back and wait for it. If it is gone for good or was reinstalled, give it up:</Note>}
          {give}
          <Button type="button" variant="normal" disabled={busy} onClick={onBack}><ArrowLeft aria-hidden /> Keep the old server</Button>
        </>
      )}
    </section>
  )
}

/** The WireGuard address to use in place of the one Ludus names, for a server behind NAT or a VPN. */
export function WireGuardAddress({ link }: { link: LudusLink }) {
  const qc = useQueryClient()
  const save = useMutation({
    mutationFn: (endpoint: string) => api("/api/ludus/endpoint", { endpoint } satisfies LudusEndpointRequest),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["ludus"] }),
  })
  const submit = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault()
    save.mutate(String(new FormData(e.currentTarget).get("endpoint") ?? "").trim())
  }
  return (
    <form onSubmit={submit}>
      <FormField name="endpoint" label="WireGuard address" defaultValue={link.endpoint} required={false} readOnly={link.endpointFromEnv} autoComplete="off" placeholder="The one Ludus names"
        hint={link.endpointFromEnv ? "Set by LUDUS_WIREGUARD_ENDPOINT in Guildhall's environment, which wins over this page."
          : "Host and UDP port, such as ludus.example.com:51820, when Guildhall cannot reach the one Ludus names. Empty uses that one."} />
      {save.isError && <Note tone="bad" role="alert" className="mt-2">{save.error.message}</Note>}
      {!link.endpointFromEnv && <Button type="submit" variant="normal" className="mt-2.5" disabled={save.isPending}>Save address</Button>}
      {save.isSuccess && <span role="status" className="ml-2.5 text-small text-muted">Saved. The tunnel opens again.</span>}
    </form>
  )
}
