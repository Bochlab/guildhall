/** How this browser's person likes a page, such as a panel's width: kept if the browser keeps anything. */
export const kept = (name: string) => { try { return localStorage.getItem("guildhall-" + name) ?? undefined } catch { return undefined } }
export const keep = (name: string, value: string) => { try { localStorage.setItem("guildhall-" + name, value) } catch { /* it is as at first on the next visit */ } }
