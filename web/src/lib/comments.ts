// A review comment on a line of a file keeps the text of that line: the file goes on changing under it.

const KEPT = 500 // bytes the server keeps of a line, so that one this long is compared by its beginning

/** The line a comment on line, then saying about, is on in text now: the nearest that says the same; 0 when none does. */
export function whereNow(text: string, line: number, about: string): number {
  const cut = new TextEncoder().encode(about).length > KEPT - 4
  const same = (l: string | undefined) => l !== undefined && (cut ? l.startsWith(about) : l.replace(/\r$/, "") === about)
  const lines = text.split("\n")
  if (same(lines[line - 1])) return line
  if (!about.trim()) return 0 // an empty line is like any other
  for (let d = 1; d < lines.length + line; d++) {
    if (same(lines[line - 1 - d])) return line - d
    if (same(lines[line - 1 + d])) return line + d
  }
  return 0
}
