// The parts of noVNC's RFB Guildhall uses (noVNC 1.7.0 ships no types; docs/API.md).
declare module "@novnc/novnc" {
  export default class RFB extends EventTarget {
    constructor(target: HTMLElement, url: string, options?: { credentials?: { password?: string }; wsProtocols?: string[] })
    scaleViewport: boolean
    background: string
    disconnect(): void
    sendCtrlAltDel(): void
    /** down: only pressed (true) or only let go (false); without it both. */
    sendKey(keysym: number, code: string | null, down?: boolean): void
    focus(): void
    /** Its own way to tell the machine where the pointer is, in the canvas, and which buttons are down. It has no public one:
     * input.test.ts says when a new version drops it. */
    _sendMouse(x: number, y: number, mask: number): void
  }
}
