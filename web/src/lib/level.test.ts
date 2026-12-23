import { describe, expect, it } from "vitest"
import { levelOf, levelProgress } from "./level"

describe("levelOf", () => {
  it("is at least 1 and the whole part of the square root of XP / 100", () => {
    expect([0, 10, 399, 400, 899, 900, 1720, 8300].map(levelOf)).toEqual([1, 1, 1, 2, 2, 3, 4, 9])
  })
})

describe("levelProgress", () => {
  it("runs from the Level's start to the next", () => {
    expect(levelProgress(0)).toEqual({ level: 1, next: 400, pct: 0 })
    expect(levelProgress(200)).toEqual({ level: 1, next: 400, pct: 50 })
    expect(levelProgress(650)).toEqual({ level: 2, next: 900, pct: 50 })
  })
})
