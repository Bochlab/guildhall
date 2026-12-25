import { useState, type ReactNode } from "react"
import { CopyButton } from "@/components/more"
import { Button } from "@/components/ui"
import { FormWindow, Window } from "@/components/Window"
import { KeyFields, MadeKey, useMakeKey } from "@/shared/MakeKey"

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

/** From a name to an agent at work: makes the key, then says once what to do with it. */
export default function AgentWindow({ onClose }: { onClose: () => void }) {
  const make = useMakeKey()
  const [on, setOn] = useState(AGENTS[0])
  if (!make.data) return (
    <FormWindow title="Let an AI agent help" line="For Claude Code, Codex, Antigravity, opencode, and others that speak MCP." action={make.isPending ? "Making it..." : "Make a key"}
      busy={make.isPending} error={make.error} onCancel={onClose} onSubmit={(v) => make.mutate(v)}>
      <div className="mt-3 grid gap-2 text-small text-muted">
        <p>You need a terminal with bash or zsh on the computer where the agent is. Make a key here, run one line there, and paste the key when it asks. The key shows only once, on the next page.</p>
        <p>With it the agent can read and change drafts, make a release, and start a Test run on real machines. It can never approve or publish.</p>
      </div>
      <div className="mt-3.5 flex flex-wrap gap-2.5"><KeyFields name="AI agent" /></div>
    </FormWindow>
  )
  return (
    <Window title="Set up your agent" onClose={onClose} className="max-w-2xl">
      <div role="group" aria-label="Your agent" className="mb-4 flex flex-wrap gap-1.5">
        {AGENTS.map((a) => <button key={a.name} type="button" className="chip" aria-pressed={a === on} onClick={() => setOn(a)}>{a.name}</button>)}
      </div>
      <ol className="grid grid-cols-[minmax(0,1fr)] gap-4.5">
        <Lines title="1. Run this once" text={on.add()} label="Copy the line">In a terminal, with bash or zsh. {on.more}</Lines>
        <li>
          <h3 className="text-ui font-semibold">2. Paste the key only when it asks</h3>
          <p className="mt-0.5 mb-1.5 text-small text-muted">Wait for "Paste the key:", then copy the key here, paste it there and press Enter. Nothing shows while you do.</p>
          <MadeKey made={make.data} />
        </li>
        <Lines title="3. Start the agent" text={on.start} label="Copy the command">Do so from any folder. Type {on.list ?? "/mcp"} in it: Guildhall is there, connected. Then ask, such as: "Read Guildhall's instructions, then let us make a Course about file permissions."</Lines>
      </ol>
      <p className="mt-4 text-small text-muted">Another agent that speaks MCP over HTTP needs the address <code className="font-mono [overflow-wrap:anywhere]">{address()}</code> and the header <code className="font-mono">Authorization: Bearer</code> with the key.</p>
      <div className="mt-4 flex justify-end"><Button type="button" onClick={onClose}>Done</Button></div>
    </Window>
  )
}

function Lines({ title, text, label, children }: { title: string; text: string; label: string; children: ReactNode }) {
  return (
    <li>
      <h3 className="text-ui font-semibold">{title}</h3>
      <p className="mt-0.5 mb-1.5 text-small text-muted">{children}</p>
      <pre tabIndex={0} aria-label={title} role="group" className="input h-auto max-h-60 overflow-auto font-mono text-small leading-[1.6] whitespace-pre-wrap [overflow-wrap:anywhere]">{text}</pre>
      <CopyButton key={text} text={text} label={label} className="mt-2" />
    </li>
  )
}
