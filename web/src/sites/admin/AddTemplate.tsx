import { useMutation, useQueryClient } from "@tanstack/react-query"
import { Plus, Upload } from "lucide-react"
import { useState } from "react"
import { Link } from "react-router"
import { upload } from "@/api/client"
import type { TemplateReview } from "@/api/types"
import { Button, Label, Note } from "@/components/ui"
import { Window } from "@/components/Window"
import { ReviewFiles } from "./ReviewFiles"

const base = "/api/ludus/library/templates/"

export function AddTemplate({ start, current, onApproved }: { start: boolean; current: boolean; onApproved: (name: string) => void }) {
  const [open, setOpen] = useState(start)
  return <>
    <Button disabled={!current} aria-haspopup="dialog" onClick={() => setOpen(true)}><Plus aria-hidden />Add template</Button>
    {open && <Add current={current} onClose={() => setOpen(false)} onApproved={onApproved} />}
  </>
}

function Add({ current, onClose, onApproved }: { current: boolean; onClose: () => void; onApproved: (name: string) => void }) {
  const [file, setFile] = useState<File>()
  const qc = useQueryClient()
  const review = useMutation({ mutationFn: (f: File) => upload<TemplateReview>(base + "review", f) })
  const approve = useMutation({
    mutationFn: (r: TemplateReview) => upload<{ id: number }>(base + "approve", file!, r.approval),
    onSuccess: async (_, r) => {
      await Promise.all(["range-library", "dependencies"].map(key => qc.invalidateQueries({ queryKey: [key] })))
      onApproved(r.name)
      onClose()
    },
  })
  const r = review.data
  const busy = review.isPending || approve.isPending
  return <Window key={r ? "review" : "choose"} title={r ? "Review template" : "Add template"} busy={busy} onClose={onClose} className={r ? "max-w-3xl" : ""}>
    {r ? <div className="grid min-w-0 gap-3">
      <p className="font-semibold [overflow-wrap:anywhere]">{r.name}</p>
      <Note tone="warn">Read each file before approval. A build runs this code with access to the Ludus host and can download software. Approving saves this version. You decide when to install and build it.</Note>
      <p className="text-small text-muted [overflow-wrap:anywhere]">{file?.name} · {r.files.length} {r.files.length === 1 ? "file" : "files"} · Version {r.digest.slice(0, 12)}</p>
      <ReviewFiles files={r.files} />
    </div> : <>
      <p>Already have a built image? Choose <b>Use in a Range</b> on its row. For a new image, upload the instructions Ludus uses to build it.</p>
      <Label htmlFor="recipe" className="mt-4"><Upload aria-hidden />Template file</Label>
      <input className="input mt-2 min-w-0 max-w-full" id="recipe" type="file" accept=".pkr.hcl,.zip,.tar,.gz,.tgz" disabled={busy}
        onChange={e => { setFile(e.target.files?.[0]); review.reset() }} />
      <p className="mt-2 text-small text-muted">One .pkr.hcl file or a ZIP or tar archive with one Packer template and its text files, up to 50 MB. Leave out passwords, keys and disk images.</p>
      <p className="mt-4 text-small">Need a starting point? <Link className="text-accent underline" to="/forge/library/ready">Explore ready-made Ranges</Link></p>
    </>}
    {!current && <p role="status">Waiting for a current Ludus inventory. If it fails, close this window and retry.</p>}
    {(review.error || approve.error) && <p role="alert" className="mt-3 text-danger">{(review.error ?? approve.error)?.message}</p>}
    <div className="mt-4 flex flex-wrap justify-end gap-2">
      <Button variant="plain" disabled={busy} onClick={onClose}>Cancel</Button>
      {r && !approve.error
        ? <Button disabled={busy || !current} onClick={() => approve.mutate(r)}>{busy ? "Saving..." : "Approve template"}</Button>
        : <Button disabled={!file || busy || !current} onClick={() => { approve.reset(); review.mutate(file!) }}>{busy ? "Reading..." : "Review template"}</Button>}
    </div>
  </Window>
}
