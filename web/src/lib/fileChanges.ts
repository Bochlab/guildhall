import type { ContentFile, FileChange, FileText } from "@/api/types"

const text = (f?: ContentFile): FileText | undefined => f && ({ text: f.text, size: f.size, sha256: f.digest, hidden: f.binary ? "not text" : "" })

/** What changed from one version's files to another's, by path; unchanged files are left out. */
export function fileChanges(from: ContentFile[], to: ContentFile[]): FileChange[] {
  const before = new Map(from.map((f) => [f.path, f]))
  const after = new Map(to.map((f) => [f.path, f]))
  return [...new Set([...before.keys(), ...after.keys()])].sort()
    .filter((path) => before.get(path)?.digest !== after.get(path)?.digest)
    .map((path) => ({ path, before: text(before.get(path)), after: text(after.get(path)) }))
}
