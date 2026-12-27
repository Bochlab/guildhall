import { forgetNotebooks, hasNotebookEdits } from "./notebook"
import { dropAnswers } from "./dropAnswers"

// Work in the Forge's editor that is not saved yet is kept in the browser tab, for one person and project (edit/work.tsx).
// Every page may be left with it: the Forge's lists mark its project. It can hold a quiz's or a Check's answers, so it
// goes when the person signs out, who is asked first, and when someone else signs in. A login that ran out keeps it.

// Assessment edits stay in memory for this tab. Never put submissions or staff marks in browser storage.
export const assessmentEdits = new Map<string, { email: string; value: unknown }>()

const PREFIX = "guildhall-forge:"
export const unsavedKey = (email: string, project: number) => `${PREFIX}${email}:${project}`
const keys = () => Object.keys(sessionStorage).filter((k) => k.startsWith(PREFIX))
/** Whether this tab keeps unsaved work of this person on a project. */
export const isUnsaved = (email: string | undefined, project: number) => !!email && sessionStorage.getItem(unsavedKey(email, project)) !== null
/** The titles of the projects this tab keeps unsaved work of. */
export const unsavedTitles = () => [
  ...keys().map((k) => (JSON.parse(sessionStorage.getItem(k)!) as { title: string }).title),
  ...(assessmentEdits.size ? ["Campaign assessment"] : []),
  ...(hasNotebookEdits() ? ["Course notebook"] : []),
]
/** Drops the unsaved work in this tab and the answers in this browser, but for this person's. */
export const dropUnsaved = (but?: string) => {
  dropAnswers(but)
  forgetNotebooks(but)
  drop(but)
  for (const [path, edit] of assessmentEdits) if (edit.email !== but) assessmentEdits.delete(path)
}
const drop = (but?: string) => keys().filter((k) => !but || !k.startsWith(PREFIX + but + ":")).forEach((k) => sessionStorage.removeItem(k))

// The browser asks before the tab closes or loads anew, on whichever page the person is by then.
if (typeof window !== "undefined") window.addEventListener("beforeunload", (e) => { if (hasNotebookEdits() || assessmentEdits.size || keys().length) e.preventDefault() })
