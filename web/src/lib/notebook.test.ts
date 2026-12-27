import { afterEach, beforeEach, expect, test, vi } from "vitest"
import { api, ApiError } from "@/api/client"
import { forgetNotebooks, hasNotebookEdits, limit, openNotebook } from "./notebook"

vi.mock("@/api/client", async (original) => ({ ...await original<typeof import("@/api/client")>(), api: vi.fn() }))
const post = vi.mocked(api)
const initial = { viewer: 2, version: 4, revision: 0, notes: "", report: "" }
const email = "learner@example.com"
const open = () => openNotebook("change", email, initial)

beforeEach(() => { vi.useFakeTimers(); post.mockReset() })
afterEach(() => { forgetNotebooks(); vi.useRealTimers() })

test("a second edit during autosave follows the first with the next revision, even after navigation", async () => {
  let finish!: () => void
  post.mockReturnValueOnce(new Promise<void>(resolve => { finish = resolve }))
  const draft = open()
  draft.edit({ ...initial, notes: "first" })
  await vi.advanceTimersByTimeAsync(800)
  expect(open()).toBe(draft)
  draft.edit({ ...initial, notes: "second" })
  await vi.advanceTimersByTimeAsync(1600)
  expect(post).toHaveBeenCalledTimes(1)
  finish()
  await vi.runAllTimersAsync()
  expect(post).toHaveBeenLastCalledWith("/api/learn/courses/change/notebook", { ...initial, notes: "second", revision: 1 })
  expect(draft.read().book.revision).toBe(2)
  expect(hasNotebookEdits()).toBe(false)
})

test("an overlong edit during a failed save still needs shortening before retry", async () => {
  post.mockRejectedValueOnce(new Error("offline"))
  const draft = open()
  draft.edit({ ...initial, report: "brief" })
  const saving = draft.save()
  draft.edit({ ...initial, report: "x".repeat(limit + 1) })
  await saving
  expect(draft.read().state).toBe("Too long")
  await draft.save()
  expect(post).toHaveBeenCalledTimes(1)
  draft.edit({ ...initial, report: "🌲".repeat(limit) })
  await vi.runAllTimersAsync()
  expect(draft.read().state).toBe("Saved")
})

test("conflicts keep both pages until the owner discards them, never retrying a stale write", async () => {
  const draft = open()
  post.mockRejectedValueOnce(new ApiError("changed", "changed", 409))
  draft.edit({ ...initial, report: "report", notes: "notes" })
  await draft.save()
  expect(open().read().state).toBe("Conflict")
  expect(open().read().book.notes).toBe("notes")
  expect(openNotebook("change", "other@example.com", { ...initial, viewer: 3 }).read().book.report).toBe("")
  forgetNotebooks(email)
  expect(hasNotebookEdits()).toBe(true)
  forgetNotebooks("other@example.com")
  await vi.runAllTimersAsync()
  expect(hasNotebookEdits()).toBe(false)
  expect(post).toHaveBeenCalledTimes(1)
})

test("access loss removes pending text and cancels further writes", async () => {
  const draft = open()
  post.mockRejectedValueOnce(new ApiError("access lost", "", 403))
  draft.edit({ ...initial, report: "private" })
  await draft.save()
  expect(draft.read()).toEqual({ state: "Unavailable", book: initial })
  expect(hasNotebookEdits()).toBe(false)
})
