import type { ReactNode } from "react"

/** A panel with its title. */
export function Panel({ id, title, children, className = "" }: { id: string; title: ReactNode; children: ReactNode; className?: string }) {
  return (
    <section className={`panel min-w-0 ${className}`} aria-labelledby={id}>
      <h2 id={id} className="section-title mb-2.5">{title}</h2>
      {children}
    </section>
  )
}
