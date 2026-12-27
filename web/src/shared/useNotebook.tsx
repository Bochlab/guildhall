import { NotebookPen } from "lucide-react"
import { lazy, Suspense, useId, useRef, useState } from "react"
import type { LearnCourse } from "@/api/types"
import { Button, Loading } from "@/components/ui"
import { useMe } from "./me"

function focusNotebook(panel: HTMLElement | null) {
  panel?.focus({ preventScroll: true })
  panel?.scrollIntoView({ block: window.innerWidth < 1024 ? "start" : "nearest" })
}

const Notebook = lazy(() => import("./Notebook"))

export function useNotebook(course?: LearnCourse, sheet?: string) {
  const me = useMe(!!course)
  const id = useId()
  const opener = useRef<HTMLButtonElement>(null)
  const [shown, show] = useState<number>()
  const enabled = me && course && course.style === "course" && !course.retired
  const open = !!enabled && shown === course.id
  function close() {
    show(undefined)
    opener.current?.focus()
  }
  return {
    open, close,
    button: enabled && <Button ref={opener} type="button" variant="normal" aria-expanded={open} aria-controls={open ? id : undefined}
      onClick={() => open ? close() : show(course.id)}><NotebookPen aria-hidden className="text-accent" /> Notebook</Button>,
    panel: open && <section key={course.id} ref={focusNotebook} tabIndex={-1} id={id} aria-label="Private notebook" className="notebook panel min-w-0"
      onKeyDown={(event) => { if (!event.defaultPrevented && event.key === "Escape") close() }}>
      <Suspense fallback={<Loading what="your notebook" />}>
        <Notebook course={course} me={me} sheet={sheet} close={close} />
      </Suspense>
    </section>,
  }
}
