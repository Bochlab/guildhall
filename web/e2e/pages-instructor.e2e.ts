import { everyPage, published } from "./pages"
import { test } from "./server"
import { onAdminPage } from "./staff"

onAdminPage(published)

test("an Instructor's pages", () => everyPage("instructor", [
  "/teach",
  "/teach/simulations",
  "/teach/classes",
  "/teach/classes/everyone",
  "/teach/classes/:class",
  "/teach/classes/:class/ranges/:range",
  "/teach/assignments",
  "/teach/assignments/new",
  "/teach/assignments/:assignment",
  "/teach/assignments/:assignment/ranges/:range",
  "/teach/courses",
  "/teach/courses/linux-first-steps",
  "/teach/courses/linux-first-steps/people",
  "/teach/courses/linux-first-steps/people/:person",
  "/teach/designs",
  "/teach/designs/kali-desktop",
  "/teach/reviews",
  "/teach/reviews/:exam/:person",
  "/forge",
]))
