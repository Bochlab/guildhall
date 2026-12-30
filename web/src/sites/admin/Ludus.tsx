import { Link as RouterLink } from "react-router"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { Check as CheckIcon, KeyRound, Plug, RefreshCw } from "lucide-react"
import { useState, type ReactNode } from "react"
import { Button, EmptyState, Note, PageHeader } from "@/components/ui"
import { CheckRow, CopyButton, ShowToo } from "@/components/more"
import { api } from "@/api/client"
import type { HealthCheck, LudusLink as Link } from "@/api/types"
import { local } from "@/lib/format"
import { Fingerprint, FingerprintCommand, LudusConnect, WireGuardAddress } from "@/shared/LudusConnect"

const TRUST: Record<string, string> = {
  confirmed: "Confirmed by an Admin, or a public CA vouches for it",
  "ca-file": "Verified with LUDUS_CA_FILE",
  fingerprint: "Pinned by LUDUS_TLS_FINGERPRINT",
}

export function LudusLink() {
  const qc = useQueryClient()
  const link = useQuery({ queryKey: ["ludus"], queryFn: () => api<Link>("/api/ludus") })
  const trust = useMutation({
    mutationFn: (fingerprint: string) => api("/api/ludus/trust", { fingerprint }),
    onSuccess: () => qc.invalidateQueries(),
  })
  const [details, setDetails] = useState(false)
  const [changing, setChanging] = useState(false)
  const l = link.data
  const unset = !!l && (!l.url || !l.keyPresent)
  const entering = changing || unset // then its form has the page's one primary button
  const failing = l?.checks.filter((c) => c.state !== "ok").length ?? 0

  return (
    <>
      <PageHeader title="Ludus" line={<>For templates, Ansible and builds, open the <RouterLink className="font-semibold text-accent hover:underline" to="/admin/library">Range Library</RouterLink>.</>}>
        <Button variant={entering ? "normal" : "primary"} onClick={() => link.refetch()} disabled={link.isFetching}>
          <RefreshCw aria-hidden className={link.isFetching ? "animate-spin" : ""} /> Check again
        </Button>
      </PageHeader>
      {link.isError && (
        <div role="alert"><EmptyState art="/art/no-signal.png" title="Cannot read the connection to Ludus" action={<Button variant="normal" onClick={() => link.refetch()}>Try again</Button>}>
          {link.error.message}
        </EmptyState></div>
      )}
      {l && (
        <>
          {l.newFingerprint && (
            <Note tone={l.fingerprint ? "bad" : "warn"} role="alert" className="mb-4">
              {l.fingerprint
                ? <><b>The Ludus certificate changed.</b> Guildhall stopped calling Ludus so the admin key is not sent to a server it does not know.</>
                : <><b>Confirm the Ludus certificate.</b> Until then Guildhall sends no key and makes no call.</>}{" "}
              {l.fingerprint && "A change is expected only if someone reinstalled Ludus or renewed its certificate. "}
              Run this on the Ludus server itself, in its console or over SSH, and compare all 32 pairs with the new fingerprint below. Trust it only if they are the same:
              <FingerprintCommand />
            </Note>
          )}
          {l.otherServer && !entering && (
            <Note tone="bad" role="alert" className="mb-4">
              <b>This is not the server Guildhall's Ranges are on.</b> Guildhall makes no call to it. If the old server still runs, point Guildhall back at it. If it is gone for good or was reinstalled, connect this one and say so; Guildhall first shows what that gives up.
              <Button variant="normal" className="mt-2.5 flex" onClick={() => setChanging(true)}><Plug aria-hidden /> Connect this server</Button>
            </Note>
          )}
          <div className="grid grid-cols-[minmax(0,1fr)] items-start gap-4.5 lg:grid-cols-[minmax(0,1fr)_minmax(360px,0.4fr)]">
            <section className="panel" aria-labelledby="server-h">
              <h2 id="server-h" className="section-title mb-3.5">Server</h2>
              {entering ? <LudusConnect link={l} onDone={() => setChanging(false)} onCancel={unset ? undefined : () => setChanging(false)} /> : <>
              <dl className="grid grid-cols-2 gap-4 text-small [&>div]:col-span-2 [&>div.half]:col-span-1">
                <Item term="Ludus URL">
                  <div className="rounded-md border bg-control px-2.5 py-1.5 font-mono text-small [overflow-wrap:anywhere]">{l.url}</div>
                  {l.urlFromEnv && <span className="text-small text-muted">Set by LUDUS_URL in Guildhall's environment, which wins over this page.</span>}
                </Item>
                <Item term="Admin API key">
                  <span className="flex items-center gap-1.5">
                    <CheckIcon className="size-4 text-green" aria-hidden />
                    {l.keyFromEnv ? <>Read from <span className="font-mono">LUDUS_API_KEY</span></> : "Stored, encrypted"}
                  </span>
                  <span className="text-small text-muted">{l.keyFromEnv ? "Set in Guildhall's environment, which wins over this page." : "It is never shown again."}</span>
                </Item>
                <Item term="Version" half>{l.version || "-"}</Item>
                <Item term="Tier" half>{l.tier || "-"}</Item>
                <Item term="Certificate fingerprint">
                  <div className="flex flex-wrap items-center gap-2">
                    <div className="min-w-0 flex-1 basis-60"><span className="font-mono text-small text-muted">SHA256</span>{l.fingerprint ? <Fingerprint of={l.fingerprint} wide /> : " -"}</div>
                    {l.fingerprint && <CopyButton text={l.fingerprint} />}
                  </div>
                  <span className="text-small text-muted">{TRUST[l.trustMode]}</span>
                </Item>
                {l.newFingerprint && (
                  <Item term="New fingerprint">
                    <div className="flex flex-wrap items-center gap-2 rounded-md border border-danger bg-panel p-2.5">
                      <div className="min-w-0 flex-1 basis-60"><Fingerprint of={l.newFingerprint} wide /></div>
                      <Button variant="normal" onClick={() => trust.mutate(l.newFingerprint)} disabled={trust.isPending}><KeyRound aria-hidden /> It matches, trust it</Button>
                    </div>
                    {trust.isError && <Note tone="bad" role="alert" className="mt-2">{trust.error.message}</Note>}
                  </Item>
                )}
              </dl>
              {!(l.urlFromEnv && l.keyFromEnv) && <Button variant="normal" className="mt-4" onClick={() => setChanging(true)}><KeyRound aria-hidden /> {l.urlFromEnv ? "Replace the key" : l.keyFromEnv ? "Change the server" : "Replace the key or server"}</Button>}
              <div className="mt-4 border-t pt-1"><WireGuardAddress link={l} /></div>
              </>}
            </section>
            <section className="panel" aria-labelledby="health-h">
              <h2 id="health-h" className="section-title mb-2">Health</h2>
              <p className="mb-1 text-small text-muted">{failing ? `${failing} of ${l.checks.length} need attention.` : `All ${l.checks.length} checks pass.`}</p>
              <ShowToo on={details} set={setDetails}>Show details for passing checks</ShowToo>
              <ul className="chk text-small">
                {l.checks.map((c: HealthCheck) => (
                  <CheckRow key={c.name} state={c.state as "ok" | "warn" | "fail"} name={c.name} value={local(c.value)}>
                    <span className={details || c.state !== "ok" ? "" : "sr-only"}>{local(c.detail)}</span>
                  </CheckRow>
                ))}
              </ul>
            </section>
          </div>
        </>
      )}
    </>
  )
}

function Item({ term, half, children }: { term: string; half?: boolean; children: ReactNode }) {
  return (
    <div className={`grid min-w-0 gap-1 ${half ? "half" : ""}`}>
      <dt className="text-small font-semibold">{term}</dt>
      <dd className="grid gap-1">{children}</dd>
    </div>
  )
}
