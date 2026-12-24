import { everyPage, published } from "./pages"
import { test } from "./server"
import { onAdminPage } from "./staff"

onAdminPage(published)

test("an Author's pages", () => everyPage("author", {
  "/forge": 6,
  "/forge/projects": 6,
  "/forge/projects/:project": 7,
  "/forge/projects/:project?step=draft": 7,
  "/forge/projects/:project?step=draft&at=units/1": 10,
  "/forge/projects/:project?step=draft&at=settings": 7,
  "/forge/projects/:project?step=draft&at=files": 7,
  "/forge/projects/:project?step=draft&at=revisions": 8,
  "/forge/projects/:design?step=draft": 9,
  "/forge/projects/:design?step=draft&at=network": 7,
  "/forge/projects/:design?step=draft&at=settings": 8,
  "/forge/preview/:preview": 6,
  "/forge/ranges": 6,
  "/forge/library/courses": 7,
  "/forge/library/courses/linux-first-steps": 9,
  "/forge/library/designs": 6,
  "/forge/library/designs/kali-desktop": 6,
  "/forge/releases": 6,
  "/profile": 6,
  "/admin": 2,
}))
