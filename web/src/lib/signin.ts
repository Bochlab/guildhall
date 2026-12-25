/**
 * Where sign-in returns to (the page asked for while signed out), carried as /login?next=: only a path on this site,
 * never another origin, and never Home, the login or the setup page. Anything else is no return at all.
 */
export function returnTo(next: string | null | undefined): string | undefined {
  if (!next || !next.startsWith("/") || next.startsWith("//") || next.startsWith("/\\")) return undefined
  // A browser drops a tab or line break from an address, which would make /<tab>/host another origin.
  if (/[\u0000-\u001f\u007f-\u009f]/.test(next)) return undefined
  if (/^\/(login|setup)?([?#]|$)/.test(next)) return undefined
  return next
}

/** The login page for someone signed out at here (path, query and hash): it names here to come back to, when worth it. */
export function loginPath(here: string) {
  const back = returnTo(here)
  return back ? `/login?${new URLSearchParams({ next: back })}` : "/login"
}

export const LAUNCHED = "guildhall.launched"
/** Whether another LMS opened Guildhall in this tab. */
export const wasLaunched = () => sessionStorage.getItem(LAUNCHED) !== null
