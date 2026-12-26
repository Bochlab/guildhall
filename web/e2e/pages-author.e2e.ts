import { everyPage, published } from "./pages"
import { test } from "./server"
import { onAdminPage } from "./staff"

onAdminPage(published)

test("an Author's pages", () => everyPage("author", [
  "/forge",
  "/forge/projects",
  "/forge/projects/:project",
  "/forge/projects/:project?tab=edit",
  "/forge/projects/:project?tab=edit&at=units/1",
  "/forge/projects/:project?tab=edit&at=settings",
  "/forge/projects/:project?tab=edit&at=files",
  "/forge/projects/:project?tab=edit&at=revisions",
  "/forge/projects/:design?tab=edit",
  "/forge/projects/:design?tab=edit&at=network",
  "/forge/projects/:design?tab=edit&at=settings",
  "/forge/preview/:preview",
  "/forge/ranges",
  "/forge/library/courses",
  "/forge/library/courses/linux-first-steps",
  "/forge/library/ready",
  "/forge/library/designs",
  "/forge/library/designs/kali-desktop",
  "/forge/releases",
  "/profile",
  "/admin",
]))
