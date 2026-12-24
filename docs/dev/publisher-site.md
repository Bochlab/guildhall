# The publisher site

Where the cmi5 packages of other publishers run, what keeps them apart from Guildhall, and what they do in practice.

## Publisher packages

- The publisher site is **a second port of Guildhall's own address (8444), with the same certificate**, renewed with it. A homelab then needs one container, one name and one certificate, and nothing to set up. `GUILDHALL_DELIVERY_URL` moves it to any other origin; Guildhall's own is refused.
- Another port is another origin, so a package's script cannot read Guildhall's pages, answers or storage. Cookies do not tell ports apart, so four more things hold: the login is HttpOnly, and its `__Host-Http-` prefix keeps a script from planting or replacing it, in a browser that knows the prefix; the API refuses a change that comes from another origin of the same site (`Origin`, `Sec-Fetch-Site: same-site`) and lets none read an answer; the publisher site takes only a launch's own lease, and a login for nothing but to refuse a launch's link opened in another browser; and the site's content policy lets a package connect, post and frame only within the site. That policy is no wall around a hostile package: a script can take its own page to another address and put what it read or what was typed into that address, which no browser lets a site forbid. `web/e2e/publisher.e2e.ts` attacks a signed-in person from inside a package, with that policy and without it; `internal/server/hosting_test.go` checks the servers' side.
- **A browser that does not know `__Host-Http-` opens no package on Guildhall's own host name.** Chrome and Edge know it from version 140 and Firefox from 143; no Safari does (MDN browser-compat-data). The others take such a cookie from a script, so a package could sign the person in as someone else. Two checks hold together, both decided by `hosting.SharesHost`, which compares the host names without the port:
  - Before each launch Guildhall's own page tries to set such a cookie (`web/src/lib/cookies.ts`). Where it sticks, nothing launches, and the row says which browsers to use, or that an Admin can give packages a separate address. The word of the page is enough, as no package has run in that browser yet.
  - A launch's link opens only with the very login that launched it. So a link passed on, even to the same person's other browser, opens nothing there and spends nothing.
  - Another host name needs neither check, be it a subdomain or the parent of Guildhall's: a page can set a `__Host-` cookie for its own name alone, and Guildhall itself answers nothing on that name (421), on any port, so a login planted there is worth nothing.
- Each request checks the login again. A login that ended closes the launch. If the database cannot answer, Guildhall refuses this request and checks again on the next one.
- Each launch has a random path of its own, and its lease cookie holds only there. A handoff clears what earlier packages stored.
- Why not something else: a **host name for each launch** separates more but needs DNS and a wildcard certificate, which few homelabs have. A **sandboxed page with an opaque origin** needs no port but breaks real packages: `localStorage` and `document.cookie` throw, `fetch` to its own files fails, and a frame cannot reach its parent.
- What the default leaves open: a package can fill the host name's cookie jar, which signs the person out (never in as someone else, in the browsers above). `GUILDHALL_DELIVERY_URL` on another registrable domain closes that.
- **Packages are not kept from each other.** They share one origin, so an approved package can read and write what another keeps in the browser, and act in another's open session for the same person: send its statements, a pass too. Approve only packages you trust. `GUILDHALL_DELIVERY_URL` keeps them from Guildhall, not from each other.

## What publishers' packages do

- cmi5.js sends each statement with `PUT statements?statementId=`, and some packages flush an empty list, which needs 200 `[]`.
- They send allowed statements on parts of the activity (`<activityId>/slide/1`), video statements without the cmi5 category, and bookmarks as state documents with `If-Match`.
- They may close without `terminated`, so read the standing when `completed` or `passed` arrives.
- A client that adds `/statements` to an endpoint ending in `/` asks for `xapi//statements`. Give an endpoint without the slash.
- An AU's `url` and its `entitlementKey` can have whitespace around them: trim both, and keep `launchParameters` as written.
- ZIPs made as a stream have 0 for the size and CRC in a local header, with the values in a data descriptor.
- A cookie with `SameSite=Strict` set on the redirect that answers a handoff from another site is not sent on the redirected request in Chromium. `Lax` is.
