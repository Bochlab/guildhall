import type { Me } from "@/api/types"
import { onOpen, type SitePage, SiteRoutes } from "@/shared/Frame"
import { Home } from "./Home"

const LearnCoursePage = onOpen(() => import("@/shared/LearnCourse"), "LearnCoursePage")
const Activity = onOpen(() => import("@/shared/LearnActivity"), "Activity")

const PAGES: SitePage[] = [
  { path: "/arena", title: "Arena", Page: Home, wide: true },
  { path: "/arena/:slug", title: "CTF", Page: LearnCoursePage },
  { path: "/arena/:slug/:unit", title: "Range Unit", Page: Activity },
]

export default function Arena({ me }: { me: Me }) {
  return <SiteRoutes me={me} site="arena" menu={[]} pages={PAGES} />
}
