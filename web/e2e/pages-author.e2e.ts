import { everyPage, published } from "./pages"
import { test } from "./server"
import { onAdminPage } from "./staff"

onAdminPage(published)

test("an Author's pages", () => everyPage("author", {
  "/forge": 6,
  "/forge/projects": 6,
  "/forge/projects/:project": 7,
  "/forge/projects/:project?tab=edit": 7,
  "/forge/projects/:project?tab=edit&at=units/1": 10,
  "/forge/projects/:project?tab=edit&at=settings": 7,
  "/forge/projects/:project?tab=edit&at=files": 7,
  "/forge/projects/:project?tab=edit&at=revisions": 8,
  "/forge/projects/:design?tab=edit": 9,
  "/forge/projects/:design?tab=edit&at=network": 8, // with the templates, whose systems the map shows
  "/forge/projects/:design?tab=edit&at=settings": 8,
  "/forge/preview/:preview": 6,
  "/forge/ranges": 6,
  "/forge/library/courses": 7,
  "/forge/library/courses/linux-first-steps": 9,
  "/forge/library/ready": 6,
  "/forge/library/designs": 6,
  "/forge/library/designs/kali-desktop": 6,
  "/forge/releases": 6,
  "/profile": 6,
  "/admin": 2,
}))
