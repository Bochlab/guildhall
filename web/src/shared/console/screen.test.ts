import { expect, test } from "vitest"
import { keyFor, sizeFor } from "./screen"

test("a desktop is asked for in a size it takes: even, no smaller than programs need, in the shape of its place", () => {
  expect(sizeFor(1440, 900)).toEqual({ width: 1440, height: 900 })
  expect(sizeFor(1441.6, 899.9)).toEqual({ width: 1440, height: 898 })
  // On a phone the picture shrinks. It keeps the shape of the room, so that it fills it.
  const phone = sizeFor(390, 700)
  expect(phone.width).toBe(800)
  expect(phone.height / phone.width).toBeCloseTo(700 / 390, 1)
  // No place and an absurd one are both still a size that remote desktop knows: 200 to 8192.
  for (const [w, h] of [[0, 0], [1, 5000], [20000, 20000], [3000, 10]]) {
    for (const n of Object.values(sizeFor(w, h))) expect(n >= 200 && n <= 8192 && n % 2 === 0, `${w} x ${h}: ${n}`).toBe(true)
  }
})

test("typed text goes to the plain screen as the keys of a US keyboard, with Shift where one holds it", () => {
  const keys = (s: string) => [...s].map((c) => { const k = keyFor(c); return k && (k.shift ? "+" : "") + String.fromCharCode(k.key) })
  expect(keys("aZ ~`/?|-_9(")).toEqual(["a", "+Z", " ", "+~", "`", "/", "+?", "+|", "-", "+_", "9", "+("])
  expect([keyFor("\n"), keyFor("\t")]).toEqual([{ key: 0xff0d, shift: false }, { key: 0xff09, shift: false }])
  expect(["\u00e9", "\u20ac", "\ud83d\ude00"].map(keyFor)).toEqual([undefined, undefined, undefined])
})
