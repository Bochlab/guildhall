import { useState } from "react"
import { Window } from "@/components/Window"
import { Button, Input, Label } from "@/components/ui"
import type { Yaml } from "./fields"
import { networkVariant } from "./networkVariant"
import { CannotWrite } from "./yaml"

type Preview = ReturnType<typeof networkVariant> & { before: string }

export function NetworkRound({ y }: { y: Yaml }) {
  const [round, setRound] = useState<string | null>(null)
  const [plan, setPlan] = useState<Preview>()
  const [undo, setUndo] = useState<Preview>()
  const [error, setError] = useState("")
  function preview(n: string) {
    setRound(n)
    setError("")
    setPlan(undefined)
    if (!/^\d{1,6}$/.test(n)) return setError("Enter a number from 0 to 999999.")
    if (typeof y.text !== "string") return setError("Wait for the design to load.")
    try {
      setPlan({ before: y.text, ...networkVariant(y.text, Number(n)) })
    } catch (e) {
      setError(e instanceof CannotWrite ? e.message : "Check the network in YAML before making a variant.")
    }
  }
  function replace(before: string, after: string) {
    if (y.run((s) => {
      if (s !== before) throw new CannotWrite("The design changed. Preview the addresses again.")
      return after
    })) setUndo(plan)
    setPlan(undefined)
    setRound(null)
  }
  return (
    <div className="mt-4 border-t border-line pt-4">
      <h3 className="text-small font-semibold">Arena rounds</h3>
      <p className="mt-1 text-small text-muted">Vary the addresses of an isolated, single-VLAN design. Start each round from the same saved copy.</p>
      <div className="mt-3 flex flex-wrap gap-2">
        <Button variant="normal" size="sm" onClick={() => preview("1")}>Preview a variant</Button>
        {undo && undo.text === y.text && <Button variant="plain" size="sm" onClick={() => replace(undo.text, undo.before)}>Undo variant</Button>}
      </div>
      {round !== null && <Window title="Network variant" first="round-number" line="The same design and round number give the same addresses." onClose={() => { setPlan(undefined); setRound(null) }}>
        <Label htmlFor="round-number" className="mt-4 mb-1">Round number</Label>
        <div className="flex items-center gap-2">
          <Input id="round-number" inputMode="numeric" value={round} onChange={(e) => preview(e.target.value)} />
          <Button variant="normal" onClick={() => preview(String(Math.floor(Math.random() * 1000000)))}>Shuffle</Button>
        </div>
        {error && <p role="alert" className="mt-4 text-ui">{error}</p>}
        {plan && <>
          <p role="status" className="mt-4 text-small text-muted">Round {round} · {plan.references} directory references updated. Each address starts with the same Range prefix.</p>
          <table className="my-3 w-full table-fixed text-left text-small">
            <thead><tr><th scope="col">Host</th><th scope="col">Current</th><th scope="col">Proposed</th></tr></thead>
            <tbody>{plan.hosts.map((h) => <tr className="border-t border-line" key={h.from}>
              <th className="py-2 pr-2 wrap-anywhere" scope="row">{h.name}</th><td>{h.from}</td><td>{h.to}</td>
            </tr>)}</tbody>
          </table>
          <p className="text-small">Only this draft changes. Check separate role files and Course instructions for fixed addresses. Save and review a separate design for each round.</p>
        </>}
        <div className="mt-4 flex flex-wrap justify-end gap-2">
          <Button variant="normal" onClick={() => { setPlan(undefined); setRound(null) }}>Cancel</Button>
          {plan && <Button onClick={() => replace(plan.before, plan.text)}>Apply to draft</Button>}
        </div>
      </Window>}
    </div>
  )
}
