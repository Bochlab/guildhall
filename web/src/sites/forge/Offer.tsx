import { useQuery } from "@tanstack/react-query"
import { Package } from "lucide-react"
import { useState } from "react"
import { Link } from "react-router"
import { api } from "@/api/client"
import type { Me, ReadyMade } from "@/api/types"
import { Button } from "@/components/ui"

export const READY = "/forge/library/ready"

export const useReady = (on = true) => useQuery({
  queryKey: ["ready-made"], queryFn: () => api<ReadyMade>("/api/forge/ready"), enabled: on,
  // What Ludus builds and installs goes on without anyone here.
  refetchInterval: ({ state: { data: d } }) => (d && (d.templates.some((t) => t.state === "building") || d.items.some((x) => x.state === "busy")) ? 10_000 : false),
})

/** On the Forge's home, until an Admin published them or says no. It stays in the Library either way. */
export function ReadyOffer({ me }: { me: Me }) {
  const key = "ready-made-hidden:" + me.email
  const [hidden, setHidden] = useState(() => { try { return !!localStorage.getItem(key) } catch { return false } })
  const ready = useReady(me.isAdmin && !hidden).data?.items.filter((x) => x.state === "ready") ?? []
  const n = ready.length
  if (hidden || !n) return null
  return (
    <section className="way main mb-5" aria-labelledby="ready-title">
      <span className="ic"><Package aria-hidden /></span>
      <div className="min-w-[min(100%,12rem)] flex-1">
        <h2 id="ready-title" className="font-display text-body font-semibold">Start with {n === 1 ? ready[0].title : `${n} ready-made Courses and Range designs`}</h2>
        <p className="text-small text-muted">{n === 1 ? "It comes with Guildhall and is" : "They come with Guildhall and are"} tested. One button publishes {n === 1 ? "it" : "them"}.</p>
      </div>
      <span className="acts">
        <Button asChild><Link to={READY}>{n === 1 ? "Look at it" : "Look at them"}</Link></Button>
        <Button variant="plain" onClick={() => { try { localStorage.setItem(key, "1") } catch { /* it is back on the next visit */ } setHidden(true) }}>Hide</Button>
      </span>
    </section>
  )
}
