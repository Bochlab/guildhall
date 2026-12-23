import { expect, test } from "vitest"
import { Tags } from "./live"

const of = <T,>(data: T, tag?: string) => async () => ({ data, tag })

test("what the page shows is read again when the server has another, and not before", async () => {
  const t = new Tags()
  const never = () => { throw new Error("asked again") }
  await t.read("/api/ranges", of("deploying", "a"), never)
  expect(t.told("/api/ranges", "a")).toBe(false)
  expect(t.told("/api/ranges", "b")).toBe(true)
  await t.read("/api/ranges", of("deployed", "b"), never)
  // The page was hidden and is shown again: the stream says once more what there is.
  expect(t.told("/api/ranges", "b")).toBe(false)
  expect(t.told("/api/ranges", "c")).toBe(true)
})

test("a slow read cannot hide a change told of while it was under way", async () => {
  const t = new Tags()
  let again = 0
  await t.read("/api/ranges", of("deploying", "a"), () => again++)
  await t.read("/api/ranges", async () => { t.told("/api/ranges", "b"); return { data: "deploying", tag: "a" } }, () => again++)
  expect(again).toBe(1)
  // One that is newer than the server's last word asks no more: the next word is on its way.
  await t.read("/api/ranges", of("destroying", "c"), () => again++)
  expect(again).toBe(1)
})

test("a read that failed is tried again after a pause that grows, but not one that was refused", async () => {
  const t = new Tags()
  const pauses: number[] = []
  const fails = (status?: number) => t.read("/api/home", async () => { throw Object.assign(new Error("no"), { status }) }, (after) => pauses.push(after)).catch(() => {})
  await fails(503)
  await fails()
  expect(pauses).toEqual([2_000, 4_000])
  await fails(403)
  expect(pauses).toHaveLength(2)
  await t.read("/api/home", of("here", "a"), () => {})
  await fails(500)
  expect(pauses[2]).toBe(2_000)
})

test("a read that failed is tried again once there is news, not at the first word", async () => {
  const t = new Tags()
  await t.read("/api/home", async () => { throw new Error("down") }, () => {}).catch(() => {})
  expect(t.told("/api/home", "a")).toBe(false)
  expect(t.told("/api/home", "b")).toBe(true)
})
