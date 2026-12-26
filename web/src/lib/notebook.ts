import { api, ApiError } from "@/api/client"
import type { CourseNotebook } from "@/api/types"

export const notebookPath = (slug: string) => `/api/learn/courses/${encodeURIComponent(slug)}/notebook`
export const limit = 32_000

const tooLong = (book: CourseNotebook) => [...book.notes].length > limit || [...book.report].length > limit

type SaveState = "Saved" | "Unsaved" | "Saving…" | "Conflict" | "Failed" | "Unavailable" | "Too long"
type Snapshot = { book: CourseNotebook; state: SaveState }

// Only dirty notebooks survive navigation within the tab. No lesson or learner text goes into browser storage.
const pending = new Map<string, NotebookDraft>()
export const hasNotebookEdits = () => pending.size > 0
export function forgetNotebooks(keep?: string) {
  for (const draft of pending.values()) if (draft.email !== keep) draft.discard()
}

export function openNotebook(slug: string, email: string, book: CourseNotebook) {
  const path = notebookPath(slug)
  const key = `${book.viewer}/${book.version}/${path}`
  return pending.get(key) ?? new NotebookDraft(key, path, email, book)
}

// One writer per Course version. A later edit can arrive while the server is saving the previous one.
class NotebookDraft {
  private current: Snapshot
  private listeners = new Set<() => void>()
  private timer?: ReturnType<typeof setTimeout>

  constructor(private key: string, private path: string, readonly email: string, book: CourseNotebook) {
    this.current = { book, state: "Saved" }
  }
  read = () => this.current
  subscribe = (listen: () => void) => {
    this.listeners.add(listen)
    return () => { this.listeners.delete(listen) }
  }
  private publish(state: SaveState, book = this.current.book) {
    this.current = { state, book }
    for (const listen of this.listeners) listen()
  }
  discard() {
    clearTimeout(this.timer)
    if (pending.get(this.key) === this) pending.delete(this.key)
  }
  edit(book: CourseNotebook) {
    clearTimeout(this.timer)
    pending.set(this.key, this)
    if (this.current.state === "Saving…") return this.publish("Saving…", book)
    if (tooLong(book)) return this.publish("Too long", book)
    this.publish("Unsaved", book)
    this.timer = setTimeout(this.save, 800)
  }
  save = async () => {
    const { book, state } = this.current
    if (pending.get(this.key) !== this || (state !== "Unsaved" && state !== "Failed")) return
    clearTimeout(this.timer)
    this.publish("Saving…")
    try {
      await api<void>(this.path, book)
      if (pending.get(this.key) !== this) return
      const next = { ...this.current.book, revision: book.revision + 1 }
      if (this.current.book !== book) {
        this.publish("Unsaved", next)
        this.edit(next)
      } else {
        this.discard()
        this.publish("Saved", next)
      }
    } catch (error) {
      if (pending.get(this.key) !== this) return
      const status = error instanceof ApiError ? (error.status ?? 0) : 0
      if ([401, 403, 404].includes(status)) {
        this.discard()
        this.publish("Unavailable", { ...book, notes: "", report: "" })
      } else this.publish(status === 409 ? "Conflict" : tooLong(this.current.book) ? "Too long" : "Failed")
    }
  }
}
