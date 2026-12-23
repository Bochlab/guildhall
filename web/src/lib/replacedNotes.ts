import type { Dependency } from "@/api/types"

/** Whether any version of the entry is recorded installed, or perhaps installed. */
const anyInstalled = (versions: Dependency[]) => versions.some((v) => v.installed || v.unsure)

/** Why a historical version never installs again: that a later version was installed only when one is recorded,
 * as otherwise the order is unknown. */
export const historyText = (d: Dependency, versions: Dependency[]) =>
  anyInstalled(versions.filter((v) => v.id !== d.id))
    ? "History: a later version was installed, so Guildhall never installs this one again"
    : "History: Guildhall never installs this version again"

/** What the main row of a Dependency entry says of its replaced version: History and Restore as under Other versions,
 * and that another version is installed only when one is recorded installed, or perhaps installed; otherwise only that
 * Guildhall recorded none, which a Build badge for a copy Ludus still lists does not contradict. */
export function replacedNotes(d: Dependency, versions: Dependency[]): { text: string; tone: string }[] {
  if (d.status !== "replaced") return []
  const notes: { text: string; tone: string }[] = []
  if (d.restores) {
    notes.push(d.build
      ? { text: "Removed from Ludus by a replacement that failed, and Ludus now lists another template of this name", tone: "text-danger" }
      : { text: "Removed from Ludus by a replacement that failed: restore it", tone: "text-gold" })
  } else if (anyInstalled(versions.filter((v) => v.id !== d.id))) {
    notes.push({ text: "Guildhall has since installed another version", tone: "text-muted" })
  } else {
    notes.push({ text: "Guildhall has no recorded installation for this name", tone: "text-gold" })
  }
  if (d.historical) notes.push({ text: historyText(d, versions), tone: "text-muted" })
  return notes
}
