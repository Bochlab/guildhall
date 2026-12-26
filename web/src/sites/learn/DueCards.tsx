import { Link } from "react-router"
import type { DueCards as Due } from "@/api/types"
import { Button } from "@/components/ui"
import { plural, unitHref } from "@/lib/course"
import { KindSign } from "@/shared/Outline"

/** The flashcards that come again today, so that nobody has to remember the day. */
export default function DueCards({ cards }: { cards: Due[] }) {
  return (
    <section aria-labelledby="cards-title">
      <h2 id="cards-title" className="section-title mb-2.5">Flashcards for today</h2>
      <ul className="rows">{cards.slice(0, 3).map((x) => (
        <li key={`${x.version}/${x.unit}`} className="way">
          <KindSign kind="flashcards" />
          <div className="min-w-[min(100%,12rem)] flex-1"><b>{x.title}</b><div className="text-small text-muted">{x.courseTitle} · {plural(x.count, "card")}</div></div>
          <div className="acts"><Button asChild variant="normal" size="sm"><Link to={unitHref({ slug: x.course, style: x.style }, { kind: "flashcards", unit: x.unit, version: x.version })}>Practice<span className="sr-only"> {x.title}</span></Link></Button></div>
        </li>
      ))}</ul>
    </section>
  )
}
