import { useQuery, useQueryClient } from "@tanstack/react-query"
import { Link, useNavigate } from "react-router"
import { api } from "@/api/client"
import type { HealthCheck, LudusLink, SetupRequest } from "@/api/types"
import { CheckRow, CopyButton } from "@/components/more"
import { Button, Loading, Note, ReadError } from "@/components/ui"
import { FormPage, SystemPage } from "@/shared/Form"
import { LudusConnect, WireGuardAddress } from "@/shared/LudusConnect"

const STEPS = ["Admin", "Ludus", "Range design"]
/** How each install shows the token. sudo looks for no program in /usr/local/bin on some systems, so that one is whole. */
const TOKEN_COMMANDS = [
  ["Docker", "docker compose exec guildhall /guildhall setup-token"],
  ["Kubernetes", "kubectl -n guildhall exec deploy/guildhall -- /guildhall setup-token"],
  ["Linux", "sudo /usr/local/bin/guildhall setup-token"],
]
/** The checks of the connection itself; the Admin page Ludus has the rest. */
const CONNECTION = ["Reachable", "Admin key", "Version", "Certificate", "Tunnel into Ranges"]

function Steps({ at }: { at: number }) {
  return (
    <ol className="my-3 flex flex-wrap gap-x-3 gap-y-1 text-small font-semibold" aria-label="Getting started">
      {STEPS.map((s, i) => (
        <li key={s} className={i === at ? "text-accent" : "text-muted"} aria-current={i === at ? "step" : undefined}>{i + 1} {s}{i < STEPS.length - 1 && <span aria-hidden className="ml-3 text-muted">›</span>}</li>
      ))}
    </ol>
  )
}

export function Setup() {
  const navigate = useNavigate()
  return (
    <FormPage
      title="Create the first Admin"
      intro="Guildhall has no accounts yet. Its one-time setup token is in a private file on the machine it runs on."
      before={
        <>
          <Steps at={0} />
          <p className="text-small text-muted">Show the token there:</p>
          <dl className="text-small">
            {TOKEN_COMMANDS.map(([where, command]) => (
              <div key={where} className="mt-2">
                <dt className="font-semibold">{where}</dt>
                <dd className="mt-0.5 flex items-center gap-2">
                  <code className="min-w-0 flex-1 rounded border bg-control px-2 py-1 font-mono text-small [overflow-wrap:anywhere] text-ink">{command}</code>
                  <CopyButton text={command} />
                </dd>
              </div>
            ))}
          </dl>
        </>
      }
      submit="Create Admin"
      fields={[
        { name: "token", label: "Setup token", autoComplete: "off" },
        { name: "email", label: "Email", type: "email", autoComplete: "username" },
        { name: "password", label: "Password", type: "password", autoComplete: "new-password", hint: "At least 12 characters." },
      ]}
      onSubmit={async (v) => {
        await api("/api/setup", { token: v.token, email: v.email, password: v.password } satisfies SetupRequest)
        navigate("/setup/ludus")
        await api("/api/login", { email: v.email, password: v.password }).catch(() => {}) // else the login page asks
      }}
      invalidates={["setup"]}
    />
  )
}

/** The second step, as the first Admin: the Ludus server. It can wait; the Admin page Ludus has the same. */
export function SetupLudus() {
  const qc = useQueryClient()
  // The tunnel opens a few seconds after the key was taken.
  const link = useQuery({ queryKey: ["ludus"], queryFn: () => api<LudusLink>("/api/ludus"), refetchInterval: (q) => (q.state.data?.version ? 3000 : false) })
  const l = link.data
  const checks = l?.checks.filter((c) => CONNECTION.includes(c.name)) ?? []
  const connected = !!l?.version
  const tunnel = checks.find((c) => c.name === "Tunnel into Ranges")
  const ready = checks.every((c) => c.state === "ok")
  return (
    <SystemPage title="Connect Ludus">
      <p className="text-small text-muted">Guildhall makes Ranges on your Ludus server, as an admin user of its own there.</p>
      <Steps at={1} />
      {!l && (link.isError ? <ReadError what="The connection to Ludus" error={link.error} onRetry={() => link.refetch()} retrying={link.isFetching} /> : <Loading what="the connection to Ludus" />)}
      {l && !connected && (
        <>
          <LudusConnect link={l} onDone={() => qc.invalidateQueries({ queryKey: ["ludus"] })} intro={<>
            <p className="text-small text-muted">Make that user on the Ludus server. Press Enter when asked for a password; the command then prints the key:</p>
            <span className="mt-2 flex items-center gap-2">
              <code className="min-w-0 flex-1 rounded border bg-control px-2 py-1 font-mono text-small [overflow-wrap:anywhere] text-ink">{ADD_USER}</code>
              <CopyButton text={ADD_USER} />
            </span>
          </>} />
          <p className="mt-3.5 text-center text-small"><Link to="/" className="text-accent underline">Skip for now</Link> <span className="text-muted">- no Range can launch until then.</span></p>
        </>
      )}
      {l && connected && (
        <>
          <Note tone={ready ? "ok" : "warn"} role="status">{ready ? "Guildhall is connected to Ludus, and the tunnel into Ranges is up." : "Ludus took the key. See below for what is still missing."}</Note>
          <ul className="chk mt-3 text-small">
            {checks.map((c: HealthCheck) => <CheckRow key={c.name} state={c.state as "ok" | "warn" | "fail"} name={c.name} value={c.value}>{c.state !== "ok" && c.detail}</CheckRow>)}
          </ul>
          {tunnel && tunnel.state !== "ok" && <WireGuardAddress link={l} />}
          <Button asChild className="mt-5 h-11 w-full"><Link to="/forge">Continue to the Forge</Link></Button>
        </>
      )}
    </SystemPage>
  )
}

const ADD_USER = "ludus users add --name guildhall --userid guildhall --email guildhall@example.com --admin"
