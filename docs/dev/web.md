# The web app

How the pages are built and kept up to date. How they look is in [Look and feel](design/README.md).

## The web app

- One program has five sites, because making content and learning from it are different jobs: Learn at `/`, the Arena with the CTFs at `/arena`, Teach at `/teach`, the Forge at `/forge`, Admin at `/admin`. Each has its own folder in `web/src/sites` with its menu, home and pages; `web/src/shared` has what several draw. `/api/me` names the sites a person may enter, by the guards the API routes use (`sitesOf` in `routes.go`), so the switcher and the server cannot disagree. A sign-in lands on Learn, or on the address it began at.
- The switcher and the menus count what waits for the person on each site: Exams to sign off and releases to review or to go on with (`/api/waiting`), and a Ludus nobody can use (`/api/status`).
- A page learns of a change from one event stream, `GET /api/events` (`internal/server/events.go`, `web/src/shared/live.ts`). It names the answers it shows, from a short list; after a write commits, the server asks each of them again as that login, through the same guards, and says which has another content (its ETag). The page then reads it. So a stream carries no data, no page polls Guildhall's own data, and while nothing is written nothing is read, but for once a minute for what the clock alone changes. A page reads nothing twice: what it has stays fresh until the stream says otherwise (`web/e2e/pages-<role>.e2e.ts` holds how much each page asks). A read the server was too busy for is tried again after a pause that grows. Where no stream is to be had, one refused as a tab too many, or held back by a proxy that waits for the end of an answer, the page reads again every minute. Only what others alone know is asked for on a timer, and only while a page shows it: often while VMs come up or change power or a template is built, once a minute else, as someone may do so in another place, and Health.
- A login that ran out leaves the page up, as it may hold what someone typed: whatever is answered 401 makes the page ask again who is signed in (`main.tsx`), and only that answer shows the notice with **Sign in again** (`Frame.tsx`). A server that does not answer never does.
- A lost login ends its stream before anything more is read: at its next look when it was ended or the person disabled, at most 4 seconds later, and within 20 seconds when it ran out. Only what watches Ludus or another server is still polled, while the page is shown.
- A hidden page closes its streams and opens them when shown, because a browser has six connections for all its tabs over HTTP/1.1. A person has at most ten; a page refused one reads once a minute. All streams together read two answers at a time, and one that finds nothing new looks less often, up to 4 seconds apart, so they never crowd out the people who click.
- A browser loads the code of the site it is on, and a page's when it is opened. The build fails when a site needs more than 122 kB of packed JavaScript to start, or loads a file of another site (`web/vite.config.ts`).
- The build packs every script, style and page once, and the binary holds and sends only that form. A file in `assets/` has its content in its name, so a browser keeps it for a year; the page that names them is asked for again each time and costs a 304. API answers and event streams are not packed.

## UI

- On a phone the Course outline opens beside Previous and Next. It uses the same units, links and restrictions as the outline beside an activity on a wide screen.
- One set of components on plain HTML (`web/src/components`): a window or drawer is a native `dialog`, so there is no component library.
- There is one look, the `:root` tokens in `web/src/index.css`, so the page is the same file for everyone and its first paint is right. The columns `people.theme` and `settings.theme` are left from when there was a choice and mean nothing now; the schema stays as the databases in use have it.
- [design/README.md](design/README.md) is the one page on the look: what a page, a list and a window do, with eight pictures. Large screens get larger text, and everything else is sized by it.
