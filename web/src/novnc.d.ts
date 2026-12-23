// The parts of noVNC's RFB Guildhall uses (noVNC 1.7.0 ships no types; docs/API.md).
declare module "@novnc/novnc" {
  export default class RFB extends EventTarget {
    constructor(target: HTMLElement, url: string, options?: { credentials?: { password?: string }; wsProtocols?: string[] })
    scaleViewport: boolean
    disconnect(): void
    sendCtrlAltDel(): void
  }
}
