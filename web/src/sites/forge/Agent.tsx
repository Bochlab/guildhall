import { lazy, Suspense, useState, type ReactNode } from "react"
import { CopyButton } from "@/components/more"
import { Button } from "@/components/ui"
import { FormWindow, Window } from "@/components/Window"
import { KeyFields, MadeKey, useMakeKey } from "@/shared/MakeKey"

const Highlight = lazy(() => import("@/shared/Highlight"))
const address = () => `${location.origin}/mcp`

// The key is typed at a prompt, so it is in no command and no shell history, and lies in the person's home, not in a
// project. All of it is one line that asks first: of two pasted lines, the agent's own command may swallow the second, and
// the shell would then run the key as a command. A key file that is there goes first, with whatever rights it had.
const ASK = "printf 'Paste the key: '; read -rs KEY && "
const KEEP = `${ASK}(umask 077; mkdir -p ~/.config/guildhall; rm -f ~/.config/guildhall/key; printf %s "$KEY" > ~/.config/guildhall/key); unset KEY; echo; `
const START = "GUILDHALL_API_KEY=$(cat ~/.config/guildhall/key) "

// How each agent is told of Guildhall once, and how it starts. Claude Code and Codex look for the key in their environment.
// opencode reads the file itself, as its background service keeps the environment it was first started with. Antigravity's
// settings know neither, so it keeps the key itself.
const AGENTS: { name: string; add: () => string; start: string; list?: string; more?: string }[] = [
  { name: "Claude Code", start: START + "claude", add: () => `${KEEP}claude mcp add --scope user --transport http guildhall '${address()}' --header 'Authorization: Bearer \${GUILDHALL_API_KEY}'` },
  { name: "Codex", start: START + "codex", add: () => `${KEEP}codex mcp add guildhall --url '${address()}' --bearer-token-env-var GUILDHALL_API_KEY` },
  { name: "Antigravity", start: "agy", add: () => `${ASK}agy mcp add --type http -H "Authorization: Bearer $KEY" guildhall '${address()}'; unset KEY; echo`,
    more: "Antigravity keeps the key in ~/.gemini/config/mcp_config.json, in your home. For a moment it is an argument of agy, which others on this computer could read. For an https address, its app takes it without that: Plugins, Installed, MCP Servers, Add MCP Server, Custom, with this address and the extra header Authorization: Bearer and the key." },
  { name: "opencode", start: "opencode", list: "/mcps", add: () => `${KEEP}opencode mcp add guildhall --global --url '${address()}' --header 'Authorization=Bearer {file:~/.config/guildhall/key}'` },
]

/** Makes a key, then shows the two things every agent asks for: the address and the key. */
export default function AgentWindow({ onClose }: { onClose: () => void }) {
  const make = useMakeKey()
  if (!make.data) return (
    <FormWindow title="Let an AI agent help" line="For any agent that takes a remote MCP server." action={make.isPending ? "Making it..." : "Make a key"}
      busy={make.isPending} error={make.error} onCancel={onClose} onSubmit={(v) => make.mutate(v)}>
      <p className="mt-3 text-small text-muted">With a key the agent can read and change drafts, make a release, and start a Test run on real machines. It can never approve or publish.</p>
      <div className="mt-3.5 flex flex-wrap gap-2.5"><KeyFields name="AI agent" /></div>
    </FormWindow>
  )
  return (
    <Window title="Connect your agent" onClose={onClose} className="max-w-2xl">
      <p className="mb-4 text-small text-muted">Add Guildhall to your agent as a remote MCP server, with this address and this key. Then ask it to read Guildhall's instructions and make something with you.</p>
      <div className="grid grid-cols-[minmax(0,1fr)] gap-4.5">
        <section aria-labelledby="mcp-address">
          <h3 id="mcp-address" className="part mb-1.5">MCP address</h3>
          <div className="flex flex-wrap items-center gap-2">
            <code className="input flex h-auto min-w-[min(100%,14rem)] flex-1 items-center font-mono text-small [overflow-wrap:anywhere]">{address()}</code>
            <CopyButton text={address()} label="Copy address" />
          </div>
        </section>
        <section aria-labelledby="mcp-key">
          <h3 id="mcp-key" className="part mb-1.5">API key</h3>
          <MadeKey made={make.data} />
          <p className="mt-1.5 text-small text-muted">If your agent asks for a header, it is <code className="font-mono">Authorization</code> with <code className="font-mono">Bearer</code>, a space and the key. In a terminal, use the commands below: they keep the key out of the shell's history.</p>
        </section>
        <Commands />
      </div>
      <div className="mt-4 flex flex-wrap items-center justify-between gap-3">
        <p className="min-w-0 flex-1 text-small text-muted"><a href="/api/forge/skills" download="guildhall-skills.zip" className="text-accent underline">Download the guides as skills</a>, for an agent that writes files in a folder of its own.</p>
        <Button type="button" onClick={onClose}>Done</Button>
      </div>
    </Window>
  )
}

/** The same for a terminal, closed until someone wants it. */
function Commands() {
  const [on, setOn] = useState(AGENTS[0])
  return (
    <details className="text-small">
      <summary className="w-fit cursor-pointer font-semibold text-muted">Show me the commands</summary>
      <div role="group" aria-label="Your agent" className="mt-3 mb-4 flex flex-wrap gap-1.5">
        {AGENTS.map((a) => <button key={a.name} type="button" className="chip" aria-pressed={a === on} onClick={() => setOn(a)}>{a.name}</button>)}
      </div>
      <ol className="grid grid-cols-[minmax(0,1fr)] gap-4.5">
        <Lines title="1. Run this once" text={on.add()} label="Copy the line">In a terminal, with bash or zsh. Wait for "Paste the key:", then press Copy key above, paste it there and press Enter. Nothing shows while you do. {on.more}</Lines>
        <Lines title="2. Start the agent" text={on.start} label="Copy the command">Do so from any folder. Type {on.list ?? "/mcp"} in it: Guildhall is there, connected.</Lines>
      </ol>
    </details>
  )
}

function Lines({ title, text, label, children }: { title: string; text: string; label: string; children: ReactNode }) {
  return (
    <li>
      <h3 className="part">{title}</h3>
      <p className="mt-0.5 mb-1.5 text-small text-muted">{children}</p>
      <pre tabIndex={0} aria-label={title} role="group" className="source-code input h-auto max-h-60 overflow-auto font-mono text-small leading-[1.6] whitespace-pre-wrap [overflow-wrap:anywhere]"><Suspense fallback={text}><Highlight source={text} language="bash" /></Suspense></pre>
      <CopyButton key={text} text={text} label={label} className="mt-2" />
    </li>
  )
}
