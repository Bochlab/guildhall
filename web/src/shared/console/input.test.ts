import { expect, test, vi } from "vitest"
import { keysymOf, placeOn, scancodeOf } from "./input"
import { whoIsThere } from "./share"
import { press } from "./watch"

test("a key goes to remote desktop by its place on the keyboard", () => {
  expect(["KeyA", "Digit0", "Tab", "ControlLeft", "Backslash", "Slash", "CapsLock", "F10", "Numpad0", "F12", "Delete", "ArrowDown", "MetaLeft", "AltRight"].map(scancodeOf))
    .toEqual([0x1e, 0x0b, 0x0f, 0x1d, 0x2b, 0x35, 0x3a, 0x44, 0x52, 0x58, 0xe053, 0xe050, 0xe05b, 0xe038])
  expect([scancodeOf("Unidentified"), scancodeOf()]).toEqual([undefined, undefined])
})

test("a key goes to a VM's own screen by what is on it", () => {
  expect([{ code: "KeyA", key: "A" }, { code: "KeyE", key: "\u00e9" }, { code: "KeyE", key: "\u20ac" }, { code: "Enter", key: "Enter" }, { code: "F12", key: "F12" }, { code: "Space", key: " " }, { code: "KeyX", key: "Dead" }].map(keysymOf))
    .toEqual([0x41, 0xe9, 0x10020ac, 0xff0d, 0xffc9, 0x20, 0])
})

test("the pointer is where it is on the picture, whatever room is left beside that", () => {
  const box = { left: 100, top: 50, width: 800, height: 800 } // a picture twice as wide as high leaves 200 above and below
  expect(placeOn(box, 1600, 800, 500, 450)).toEqual({ x: 0.5, y: 0.5 })
  expect(placeOn(box, 1600, 800, 100, 250)).toEqual({ x: 0, y: 0 })
  expect(placeOn(box, 1600, 800, 500, 240)).toBeUndefined()
  expect(placeOn({ ...box, width: 0 }, 1600, 800, 500, 450)).toBeUndefined()
})

test("keys pressed together are let go the other way round", () => {
  const act = vi.fn()
  press(act, "ControlLeft", "AltLeft", "Delete")
  expect(act.mock.calls.map(([i]) => `${i.do} ${i.code}`)).toEqual(["key ControlLeft", "key AltLeft", "key Delete", "keyup Delete", "keyup AltLeft", "keyup ControlLeft"])
})

test("a participant reads who is there and what they do", () => {
  expect(whoIsThere([])).toBe("")
  expect(whoIsThere([{ name: "Coach Rivera", does: "watch" }, { name: "Ana Ruiz", does: "watch" }])).toBe("Coach Rivera and Ana Ruiz watch your screen.")
  expect(whoIsThere([{ name: "Ana Ruiz", does: "watch" }, { name: "Coach Rivera", does: "control" }])).toBe("Coach Rivera helps on your screen: you both have its keyboard and pointer. Ana Ruiz watches your screen.")
})

test("noVNC still has the way to move the pointer that somebody who helps goes by", async () => {
  const src = await import("../../../node_modules/@novnc/novnc/core/rfb.js?raw") as { default: string }
  expect(src.default).toMatch(/\n {4}_sendMouse\(x, y, mask\) \{/)
})
