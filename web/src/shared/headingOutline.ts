/** Count only the Markdown heading levels present in the current branch. */
export function headingOutline(start: 2 | 3 | 4) {
  const ancestors: number[] = []
  return (depth: number) => {
    while (ancestors.length && ancestors[ancestors.length - 1] >= depth) ancestors.pop()
    const level = Math.min(start + ancestors.length, 6)
    ancestors.push(depth)
    return level
  }
}
