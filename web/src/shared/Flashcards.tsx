import { Check, RotateCcw } from "lucide-react"
import { useEffect, useRef, useState } from "react"
import type { AUCard } from "@/api/types"
import { Button, Note } from "@/components/ui"
import { plural } from "@/lib/course"
import { day } from "@/lib/format"

/** The flashcards of a unit, one at a time. A missed card comes back in the same round, and again the next day. */
export default function Flashcards({ cards, review, disabled, calm, onSay }: { cards: AUCard[]; review: boolean; disabled: boolean; /** the page has another next step */ calm: boolean; onSay: (key: string, knew: boolean) => Promise<boolean> }) {
  // Missed ones come first, then the rest in the Author's order.
  const [round, setRound] = useState(() => cards.filter((c) => c.due).sort((a, b) => Number(!!b.missed) - Number(!!a.missed)).map((c) => c.key))
  const [turned, setTurned] = useState(false)
  const [step, setStep] = useState(0)
  const turn = useRef<HTMLButtonElement>(null), back = useRef<HTMLDivElement>(null), done = useRef<HTMLParagraphElement>(null)
  useEffect(() => { if (step) (turn.current ?? done.current)?.focus() }, [step])
  useEffect(() => { if (turned) back.current?.focus() }, [turned])
  if (review) {
    return (
      <Box>
        <ul className="grid gap-2">{cards.map((c) => (
          <li key={c.key} className="rounded-md border border-line bg-control p-3 whitespace-pre-wrap [overflow-wrap:anywhere]"><p className="font-semibold">{c.front}</p><p className="mt-1 text-muted">{c.back}</p></li>
        ))}</ul>
      </Box>
    )
  }
  const card = cards.find((c) => c.key === round[0])
  const say = async (knew: boolean) => {
    if (!card || !(await onSay(card.key, knew))) return
    setRound((r) => (knew ? r.slice(1) : [...r.slice(1), r[0]]))
    setTurned(false)
    setStep((n) => n + 1)
  }
  const again = () => { setRound(cards.map((c) => c.key)); setTurned(false); setStep((n) => n + 1) }
  if (!card) {
    const first = cards.map((c) => c.next).filter((n) => !!n).sort()[0]
    const missed = cards.filter((c) => c.missed).length
    return (
      <Box>
        <p ref={done} tabIndex={-1} className="font-semibold outline-none">That is all for now.</p>
        <p className="mt-1 text-muted">{missed > 0 && `You missed ${plural(missed, "card")}. `}{first && `The next card comes again on ${day(first)}: open this activity then.`}</p>
        <Button variant="normal" className="mt-3" disabled={disabled} onClick={again}><RotateCcw aria-hidden /> Go through all of them again</Button>
      </Box>
    )
  }
  return (
    <Box>
      <p className="mb-2 text-small text-muted">{plural(round.length, "card")} to go{card.missed ? ", one you missed before" : ""}</p>
      <div className="grid min-h-48 content-center gap-3 rounded-md border border-line bg-control p-5 text-center text-lead whitespace-pre-wrap [overflow-wrap:anywhere]">
        <p className="font-semibold">{card.front}</p>
        {turned && <div ref={back} tabIndex={-1} className="border-t border-line pt-3 outline-none">{card.back}</div>}
      </div>
      <div className="mt-3 flex flex-wrap justify-center gap-2">
        {turned
          ? <><Button variant="normal" disabled={disabled} onClick={() => say(false)}><RotateCcw aria-hidden /> Not yet</Button><Button variant={calm ? "normal" : "primary"} disabled={disabled} onClick={() => say(true)}><Check aria-hidden /> I knew it</Button></>
          : <Button ref={turn} variant={calm ? "normal" : "primary"} disabled={disabled} onClick={() => setTurned(true)}>Show the answer</Button>}
      </div>
      {!turned && !step && <Note tone="info" className="mt-4">Say the answer to yourself first. A card you did not know comes back until you do, and again tomorrow; one you knew comes back after a few days.</Note>}
    </Box>
  )
}

const Box = ({ children }: { children: React.ReactNode }) => (
  <section className="panel" aria-labelledby="cards-title"><h2 id="cards-title" className="section-title mb-2">Flashcards</h2>{children}</section>
)
