import { notifyManager, QueryClient, QueryObserver } from "@tanstack/react-query"
import { expect, test } from "vitest"
import { keepFailures } from "./failures"

test("a failed read shows its failure until it has an answer, and is forgotten when nothing shows it", async () => {
  const qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  keepFailures(qc.getQueryCache())
  let answer = (): Promise<string> => Promise.reject(new Error("unavailable"))
  const options = { queryKey: ["x"], queryFn: async () => { await new Promise((done) => setTimeout(done, 20)); return answer() } }
  const seen: string[] = []
  const read = new QueryObserver(qc, options)
  // As useQuery does: told once a change is through, it reads what is so then.
  const stop = read.subscribe(notifyManager.batchCalls(() => {
    const r = read.getCurrentResult(), now = `${r.status} ${r.fetchStatus} ${r.error?.message ?? ""}`
    if (now !== seen.at(-1)) seen.push(now)
  }))
  await expect.poll(() => read.getCurrentResult().status).toBe("error")

  seen.length = 0
  await read.refetch()
  await expect.poll(() => seen).toEqual(["error fetching unavailable", "error idle unavailable"])

  answer = () => Promise.resolve("here")
  seen.length = 0
  await read.refetch()
  await expect.poll(() => seen).toEqual(["error fetching unavailable", "success idle "])

  // One that is reset starts over.
  answer = () => Promise.reject(new Error("unavailable"))
  await read.refetch()
  seen.length = 0
  await qc.resetQueries({ queryKey: ["x"] })
  await expect.poll(() => seen).toEqual(["pending fetching ", "error idle unavailable"])

  // The same after it was left: whoever comes back sees it loading.
  const other = { ...options, queryKey: ["y"] }
  const first = new QueryObserver(qc, other)
  const leave = first.subscribe(() => {})
  await expect.poll(() => first.getCurrentResult().status).toBe("error")
  leave()
  const back = new QueryObserver(qc, other)
  const end = back.subscribe(() => {})
  expect(back.getCurrentResult().status).toBe("pending")
  end()
  stop()
  qc.clear()
})
