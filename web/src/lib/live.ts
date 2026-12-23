/** What the server last said of the answers being followed, and what this page has read of them, by their tags. A page
 * reads an answer again when it is another one than it shows. */
export class Tags {
  private said = new Map<string, string>()
  private have = new Map<string, string>()
  private failed = new Map<string, number>()

  /** The server says path's answer is tag now. It returns whether the page shows another one. */
  told(path: string, tag: string) {
    const before = this.said.get(path)
    this.said.set(path, tag)
    const have = this.have.get(path)
    // The first word after a page opened is news only against an answer it has: a read under way comes after it, or asks
    // again by itself (read).
    return have === undefined ? before !== undefined && before !== tag : have !== tag
  }

  /** Reads path with get. again is called with how long to wait before another read: at once when the server told of
   * another answer meanwhile, as this one is old, and after a pause when the server could not answer. */
  async read<T>(path: string, get: () => Promise<{ data: T; tag?: string }>, again: (after: number) => void) {
    const before = this.said.get(path)
    this.have.delete(path)
    let got
    try {
      got = await get()
    } catch (e) {
      const n = this.failed.get(path) ?? 0
      this.failed.set(path, n + 1)
      const status = (e as { status?: number }).status // none when it did not reach the server
      if (status === undefined || status >= 500) again(Math.min(PAUSE * 2 ** n, MOST))
      throw e
    }
    this.failed.delete(path)
    if (got.tag !== undefined) this.have.set(path, got.tag)
    const said = this.said.get(path)
    if (got.tag !== undefined && said !== before && said !== got.tag) again(0)
    return got.data
  }
}

const PAUSE = 2_000
const MOST = 60_000
