import { afterEach, expect, test } from "vitest"
import { nameOf, setNames } from "./names"

afterEach(() => setNames([]))

test("a person goes by their name, else by their email before the @", () => {
  setNames([{ email: "sam@example.com", name: "Sam Lee" }, { email: "kim@example.com", name: "" }])
  expect([nameOf("sam@example.com"), nameOf("kim@example.com"), nameOf("ana@example.com")]).toEqual(["Sam Lee", "kim", "ana"])
})

test("two people of one name are told apart", () => {
  setNames([{ email: "sam@example.com", name: "Alex Roe" }, { email: "alex@example.com", name: "alex roe" }])
  expect([nameOf("sam@example.com"), nameOf("alex@example.com")]).toEqual(["Alex Roe (sam)", "alex roe (alex)"])
  setNames([{ email: "sam@example.com", name: "Alex Roe" }, { email: "sam@example.org", name: "Alex Roe" }])
  expect([nameOf("sam@example.com"), nameOf("sam@example.org")]).toEqual(["Alex Roe (sam@example.com)", "Alex Roe (sam@example.org)"])
})

test("a page that just read a name shows it before the list of names has it", () => {
  setNames([{ email: "sam@example.com", name: "Sam Lee" }, { email: "alex@example.com", name: "Sam Lee" }])
  expect([nameOf("new@example.com", "Noa Berg"), nameOf("sam@example.com", "Sam Reed"), nameOf("sam@example.com", "Sam Lee"), nameOf("kim@example.com", "")]).toEqual(["Noa Berg", "Sam Reed", "Sam Lee (sam)", "kim"])
})
