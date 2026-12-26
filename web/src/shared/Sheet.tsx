import { Download, Printer } from "lucide-react"
import { createPortal } from "react-dom"
import { CopyButton } from "@/components/more"
import { Button } from "@/components/ui"
import { sheetText } from "@/lib/sheetText"
import { CourseMarkdown } from "./CourseMarkdown"
import "./sheet.css"

/** A page made to be kept: its text to paste from, as a copy or a file, and what goes on paper in place of the whole site. */
export default function Sheet({ course, edition, title, ...page }: { course: string; edition: string; title: string; courseId: number; files?: string; path: string; text: string }) {
  const from = `${course}, ${edition}`, text = sheetText(title, from, page.text)
  const save = () => {
    const a = document.createElement("a")
    a.href = URL.createObjectURL(new Blob([text], { type: "text/plain" }))
    a.download = `${title.toLowerCase().replace(/[^\p{L}\p{N}]+/gu, "-").replace(/^-|-$/g, "") || "sheet"}.txt`
    a.click()
    setTimeout(() => URL.revokeObjectURL(a.href), 60_000)
  }
  return (
    <>
      <div role="group" aria-label="Keep this sheet" className="flex flex-wrap items-center gap-2">
        <CopyButton text={text} label="Copy as text" />
        <Button variant="normal" size="sm" onClick={save}><Download aria-hidden /> Download</Button>
        <Button variant="normal" size="sm" onClick={() => window.print()}><Printer aria-hidden /> Print</Button>
      </div>
      {createPortal(
        <article className="sheet">
          <p className="from">{from}</p>
          <p className="title">{title}</p>
          <CourseMarkdown {...page} />
        </article>, document.body)}
    </>
  )
}
