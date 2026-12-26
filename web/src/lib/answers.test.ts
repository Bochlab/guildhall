import { afterEach, beforeEach, expect, test, vi } from "vitest"
import { answersOf, giveAnswers, keepAnswer, readAnswers } from "./answers"
import { dropAnswers } from "./dropAnswers"

/** A browser's storage, whose keys are its own as in a browser. */
function storage() {
  const s = {} as Record<string, string>
  const does = { getItem: (k: string) => s[k] ?? null, setItem: (k: string, v: string) => { s[k] = v }, removeItem: (k: string) => { delete s[k] } }
  for (const [name, value] of Object.entries(does)) Object.defineProperty(s, name, { value })
  return s
}
beforeEach(() => { vi.stubGlobal("localStorage", storage()); vi.stubGlobal("sessionStorage", storage()) })
afterEach(() => { dropAnswers(); vi.unstubAllGlobals() })

const alex = answersOf("alex@example.com", "linux:1:take-over")

test("answers to Checks are kept as they are typed, for one person, unit and Range", () => {
  keepAnswer(alex, alex + 7, "port", "22")
  keepAnswer(alex, alex + 7, "user", "sam")
  expect(readAnswers(alex + 7)).toEqual({ port: "22", user: "sam" })
  expect(readAnswers(answersOf("sam@example.com", "linux:1:take-over") + 7)).toEqual({})
  expect(readAnswers(answersOf("alex@example.com", "linux:2:take-over") + 7)).toEqual({})
})

test("a new Range has other flags, so what was typed for the one before goes", () => {
  keepAnswer(alex, alex + 7, "port", "22")
  expect(readAnswers(alex + 8)).toEqual({})
  keepAnswer(alex, alex + 8, "port", "2222")
  expect(readAnswers(alex + 7)).toEqual({})
  expect(readAnswers(alex + 8)).toEqual({ port: "2222" })
})

test("what was typed before the Range is there is for the Range that comes, and not for the one after it", () => {
  keepAnswer(alex, alex + 0, "port", "22")
  expect(readAnswers(alex + 7)).toEqual({ port: "22" })
  keepAnswer(alex, alex + 7, "user", "sam")
  expect(readAnswers(alex + 7)).toEqual({ port: "22", user: "sam" })
  expect(readAnswers(alex + 8)).toEqual({})
})

test("what was typed early goes to the Range that comes even when nothing more is typed", () => {
  keepAnswer(alex, alex + 0, "port", "22")
  giveAnswers(alex, alex + 0) // still none
  giveAnswers(alex, alex + 7)
  expect(readAnswers(alex + 7)).toEqual({ port: "22" })
  expect(readAnswers(alex + 8)).toEqual({})
})

test("an Exam's answers go with the tab, and at sign-out", () => {
  const exam = answersOf("alex@example.com", "linux:1:take-over", true)
  keepAnswer(exam, exam + 7, "port", "22")
  expect(readAnswers(exam + 7)).toEqual({ port: "22" })
  expect(Object.keys(localStorage)).toEqual([])
  dropAnswers("alex@example.com")
  expect(readAnswers(exam + 7)).toEqual({ port: "22" })
  dropAnswers("sam@example.com")
  expect(readAnswers(exam + 7)).toEqual({})
})

test("nobody finds the answers of the person before, and other things the browser keeps stay", () => {
  const sam = answersOf("sam@example.com", "linux:1:take-over")
  localStorage.setItem("guildhall-way", "path")
  keepAnswer(alex, alex + 7, "port", "22")
  keepAnswer(sam, sam + 9, "port", "80")
  dropAnswers("sam@example.com")
  expect([readAnswers(alex + 7), readAnswers(sam + 9)]).toEqual([{}, { port: "80" }])
  dropAnswers()
  expect(Object.keys(localStorage)).toEqual(["guildhall-way"])
})

test("in a browser that keeps nothing the answers last as long as the page", () => {
  vi.stubGlobal("localStorage", { getItem() { throw new Error("no") }, setItem() { throw new Error("no") } })
  keepAnswer(alex, alex + 7, "port", "22")
  expect(readAnswers(alex + 7)).toEqual({ port: "22" })
  dropAnswers()
  expect(readAnswers(alex + 7)).toEqual({})
})
