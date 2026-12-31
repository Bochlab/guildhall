import type { ScreenInput } from "@/api/types"

/** The keys of a keyboard by their place on it, as a PC keyboard numbers them: what remote desktop is told. The machine makes
 * the letter of it that its own layout has there. */
const ROWS: [first: number, codes: string][] = [
  [0x01, "Escape Digit1 Digit2 Digit3 Digit4 Digit5 Digit6 Digit7 Digit8 Digit9 Digit0 Minus Equal Backspace Tab"],
  [0x10, "KeyQ KeyW KeyE KeyR KeyT KeyY KeyU KeyI KeyO KeyP BracketLeft BracketRight Enter ControlLeft"],
  [0x1e, "KeyA KeyS KeyD KeyF KeyG KeyH KeyJ KeyK KeyL Semicolon Quote Backquote ShiftLeft Backslash"],
  [0x2c, "KeyZ KeyX KeyC KeyV KeyB KeyN KeyM Comma Period Slash ShiftRight NumpadMultiply AltLeft Space CapsLock"],
  [0x3b, "F1 F2 F3 F4 F5 F6 F7 F8 F9 F10"],
  [0x46, "ScrollLock Numpad7 Numpad8 Numpad9 NumpadSubtract Numpad4 Numpad5 Numpad6 NumpadAdd Numpad1 Numpad2 Numpad3 Numpad0 NumpadDecimal"],
  [0x56, "IntlBackslash F11 F12"],
  [0xe01c, "NumpadEnter ControlRight"], [0xe035, "NumpadDivide"], [0xe037, "PrintScreen AltRight"],
  [0xe045, "NumLock Pause Home ArrowUp PageUp"], [0xe04b, "ArrowLeft"], [0xe04d, "ArrowRight"], [0xe04f, "End ArrowDown PageDown Insert Delete"],
  [0xe05b, "MetaLeft MetaRight ContextMenu"],
]
const SCANCODES = new Map(ROWS.flatMap(([first, codes]) => codes.split(" ").map((c, i) => [c, first + i] as const)))
export const scancodeOf = (code = "") => SCANCODES.get(code)

/** The same for a VM's own screen, which takes what is on a key: a character as it is, and any other key by its number there. */
const KEYSYMS: Record<string, number> = {
  Backspace: 0xff08, Tab: 0xff09, Enter: 0xff0d, NumpadEnter: 0xff8d, Pause: 0xff13, ScrollLock: 0xff14, Escape: 0xff1b, Home: 0xff50, ArrowLeft: 0xff51, ArrowUp: 0xff52, ArrowRight: 0xff53, ArrowDown: 0xff54,
  PageUp: 0xff55, PageDown: 0xff56, End: 0xff57, PrintScreen: 0xff61, Insert: 0xff63, ContextMenu: 0xff67, NumLock: 0xff7f, ShiftLeft: 0xffe1, ShiftRight: 0xffe2, ControlLeft: 0xffe3, ControlRight: 0xffe4,
  CapsLock: 0xffe5, AltLeft: 0xffe9, AltRight: 0xffea, MetaLeft: 0xffeb, MetaRight: 0xffec, Delete: 0xffff,
}
export function keysymOf({ code = "", key = "" }: Pick<ScreenInput, "code" | "key">) {
  const named = KEYSYMS[code] ?? (/^F([1-9]|1[0-2])$/.test(code) ? 0xffbd + Number(code.slice(1)) : undefined)
  if (named) return named
  const c = [...key].length === 1 ? key.codePointAt(0)! : 0
  return c > 0xff ? 0x1000000 + c : c >= 0x20 ? c : 0
}

/** What somebody did over a picture of w by h that is fitted into box, or nothing beside it. */
export function placeOn(box: { left: number; top: number; width: number; height: number }, w: number, h: number, x: number, y: number) {
  const scale = Math.min(box.width / w, box.height / h)
  if (!(scale > 0)) return
  const at = { x: (x - box.left - (box.width - w * scale) / 2) / (w * scale), y: (y - box.top - (box.height - h * scale) / 2) / (h * scale) }
  return at.x < 0 || at.y < 0 || at.x > 1 || at.y > 1 ? undefined : at
}
