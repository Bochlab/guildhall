import { Printer } from "lucide-react"
import { createPortal } from "react-dom"
import { Button } from "@/components/ui"
import { CourseMarkdown } from "./CourseMarkdown"
import "./sheet.css"

/** A page made to be printed: the button, and what goes on paper in place of the whole site. */
export default function Sheet({ course, edition, title, ...page }: { course: string; edition: string; title: string; courseId: number; files?: string; path: string; text: string }) {
  return (
    <>
      <Button variant="normal" className="w-fit" onClick={() => window.print()}><Printer aria-hidden /> Print this sheet</Button>
      {createPortal(
        <article className="sheet">
          <p className="from">{course}, {edition}</p>
          <p className="title">{title}</p>
          <CourseMarkdown {...page} />
        </article>, document.body)}
    </>
  )
}
