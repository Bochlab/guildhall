import { expect, test } from "vitest"
import { winding } from "./PathMap"

test("the way winds: every stop is beside or under the one before", () => {
  expect(winding(5, 2)).toEqual([{ x: 0, y: 0 }, { x: 1, y: 0 }, { x: 1, y: 1 }, { x: 0, y: 1 }, { x: 0, y: 2 }])
  for (const columns of [1, 2, 3, 5, 8]) {
    const at = winding(17, columns)
    expect(new Set(at.map((p) => `${p.x},${p.y}`)).size).toBe(17)
    for (const [i, p] of at.slice(1).entries()) expect(Math.abs(p.x - at[i].x) + Math.abs(p.y - at[i].y), `${columns} columns, stop ${i + 2}`).toBe(1)
  }
})
