import type { Query, QueryCache } from "@tanstack/react-query"

/**
 * A read that failed and never had an answer shows its failure until it has one: TanStack Query shows it as pending again
 * each time it is read, so the message and its Retry would come and go, and with them the keyboard's place on the page.
 * One that no page shows any more is forgotten, so whoever comes back later sees it loading, unless a Retry is still under way.
 */
export function keepFailures(cache: QueryCache) {
  const failed = new WeakMap<Query, Error>()
  cache.subscribe((e) => {
    if (e.type === "observerRemoved" && !e.query.getObserversCount()) failed.delete(e.query)
    if (e.type !== "updated") return
    const { action, query } = e, error = failed.get(query)
    if (action.type === "error" && query.getObserversCount()) failed.set(query, action.error as Error)
    else if (action.type === "success" || (action.type === "setState" && query.state.status === "pending")) failed.delete(query) // answered, or reset
    else if (action.type === "fetch" && error && query.state.status === "pending") query.setState({ status: "error", error })
  })
}
