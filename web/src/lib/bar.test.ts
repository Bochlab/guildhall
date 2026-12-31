import { expect, test } from "vitest"
import { barTone } from "./bar"

test("a bar toward done is red below 40%, gold from there and green from 90%", () => {
  expect([0, 39, 40, 89, 90, 100].map((n) => barTone("done", n, 100))).toEqual(["red", "red", "gold", "gold", "green", "green"])
  expect(barTone("done", 0, 0)).toBe("red")
})

test("where more is worse it is the other way round", () => {
  expect([0, 39, 40, 89, 90, 100, 140].map((n) => barTone("load", n, 100))).toEqual(["green", "green", "gold", "gold", "red", "red", "red"])
})

test("XP and the steps of a launch have no level", () => {
  expect([barTone("xp", 1, 100), barTone("steps", 1, 100)]).toEqual([undefined, undefined])
})
