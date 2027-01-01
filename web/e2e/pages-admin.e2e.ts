import { everyPage, published } from "./pages"
import { test } from "./server"
import { onAdminPage } from "./staff"

onAdminPage(published)

test("an Admin's pages", () => everyPage("admin", [
  "/",
  "/teach",
  "/teach/courses/linux-first-steps",
  "/teach/designs/kali-desktop",
  "/forge/projects/:project",
  "/admin",
  "/admin/people",
  "/admin/people?person=:person",
  "/admin/people/organizations",
  "/admin/ludus",
  "/admin/ludus/ranges", // with the Instructor's failed Range open on it
  "/admin/ludus/content",
  "/admin/ludus/sources",
  "/admin/library",
  "/admin/library/ansible",
  "/admin/library/sources",
  "/admin/library/jobs",
  "/admin/settings",
  "/admin/settings/forge",
  "/admin/settings/simulations",
  "/admin/settings/records",
  "/admin/settings/lms",
  "/admin/audit",
  "/admin/audit/exports",
  "/admin/health",
]))
