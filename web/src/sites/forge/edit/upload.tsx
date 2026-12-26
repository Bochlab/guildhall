import { Upload } from "lucide-react"
import { type RefObject, useEffect, useRef, useState } from "react"
import { flushSync } from "react-dom"
import { Button, Input, Label, Note } from "@/components/ui"
import { plural } from "@/lib/course"
import { plain } from "@/lib/forge"
import { FormField } from "@/shared/Form"
import { FormWindow } from "@/components/Window"
import { Replaced, type Work } from "./work"

// The most one file of a Course may be (maxCourseFile in internal/catalog).
const MAX = 30 << 20

export async function base64(f: Blob) {
  const url = await new Promise<string>((done, fail) => { const r = new FileReader(); r.onload = () => done(r.result as string); r.onerror = () => fail(new Error("The file cannot be read.")); r.readAsDataURL(f) })
  return url.slice(url.indexOf(",") + 1)
}

/** Why a file is not taken; undefined when it is. */
const refuse = (f: File) => (f.size > MAX ? f.name + " is " + (f.size / (1 << 20)).toFixed(1) + " MB; a Course file may be at most 30 MB." : undefined)

/** A free name in folder for an uploaded file, made of what every system takes. */
export function nameFor(name: string, folder: string, taken: Set<string>, keep = false) {
  const dot = name.lastIndexOf("."), asIs = keep && /^[A-Za-z0-9_][A-Za-z0-9._-]*$/.test(name)
  let stem = dot > 0 ? name.slice(0, dot) : name, ext = dot > 0 ? name.slice(dot) : ""
  if (!asIs) { stem = plain(stem) || "file"; ext = ext && "." + plain(ext) }
  let path = folder + stem + ext
  for (let n = 2; taken.has(path); n++) path = folder + stem + "-" + n + ext
  taken.add(path)
  return path
}

/** Uploads files into a folder as one revision, all or none of them, and answers their paths in order. keep leaves a name that is fine as it is. */
async function uploadTo(w: Work, folder: string, files: File[], note: string, keep = false) {
  const data = await Promise.all(files.map(base64))
  return w.add.mutateAsync({ note, make: (taken) => Object.fromEntries(files.map((f, i) => [nameFor(f.name, folder, taken, keep), data[i]])) })
}

/** A button that asks for files. */
function PickFiles({ label, accept, multiple, busy, onPick }: { label: string; accept?: string; multiple?: boolean; busy?: boolean; onPick: (files: File[]) => void }) {
  const input = useRef<HTMLInputElement>(null)
  return (
    <>
      <Button type="button" variant="normal" size="sm" disabled={busy} onClick={() => input.current?.click()}><Upload aria-hidden /> {busy ? "Uploading..." : label}</Button>
      <FileInput {...{ input, label, accept, multiple, onPick }} />
    </>
  )
}

function FileInput({ input, onPick, label, ...rest }: { input: RefObject<HTMLInputElement | null>; label: string; accept?: string; multiple?: boolean; onPick: (files: File[]) => void }) {
  return <input ref={input} type="file" hidden aria-label={label} {...rest} onChange={(e) => {
    const files = [...(e.currentTarget.files ?? [])]
    e.currentTarget.value = ""
    if (files.length) onPick(files)
  }} />
}

const IMAGES = "image/png,image/jpeg,image/gif,image/webp"

/** Any files, such as a recording and its captions, into a folder of the project. */
export function UploadFiles({ w, root, onDone }: { w: Work; root: string; onDone: (path: string) => void }) {
  const [files, setFiles] = useState<File[]>([])
  const [problem, setProblem] = useState("")
  const media = files.some((f) => /\.(mp4|webm|mp3|m4a|ogg|vtt)$/i.test(f.name))
  return (
    <>
      <PickFiles label="Upload files" multiple onPick={(all) => { const bad = all.map(refuse).filter(Boolean).join(" "); setProblem(bad); if (!bad) { w.add.reset(); setFiles(all) } }} />
      {problem && <Note tone="bad" role="alert" className="w-full">{problem}</Note>}
      {files.length > 0 && (
        <FormWindow title={"Upload " + plural(files.length, "file")} line="They are saved with the project at once, as one revision." action={w.add.isPending ? "Saving..." : "Upload"}
          busy={w.add.isPending} error={w.add.error} onCancel={() => setFiles([])} onSubmit={async (v) => {
            const paths = await uploadTo(w, v.folder.trim().replace(/\/*$/, "/"), files, "Uploaded " + plural(files.length, "file"), true).catch(() => undefined)
            if (!paths) return
            flushSync(() => setFiles([])) // nothing behind an open window takes the focus
            onDone(paths[0])
          }}>
          <ul className="mt-3 list-disc pl-5 font-mono text-small [overflow-wrap:anywhere]">{files.map((f, i) => <li key={i}>{f.name}</li>)}</ul>
          <FormField name="folder" label="Folder" defaultValue={root + (media ? "media/" : "")} autoComplete="off" hint="A file of the same name stays: the new one gets a number." />
        </FormWindow>
      )}
    </>
  )
}

/** Pictures for a page: picked together, described one by one, and saved at once. onDone gets where the page finds each, and what it shows. */
export function useImages({ w, folder, from, onDone }: { w: Work; folder: string; /** the way from the page's folder to folder */ from: string; onDone: (all: { src: string; alt: string }[]) => void }) {
  const [files, setFiles] = useState<File[]>([])
  const [problem, setProblem] = useState("")
  const input = useRef<HTMLInputElement>(null)
  const take = (all: File[]) => {
    const bad = all.map((f) => (IMAGES.split(",").includes(f.type) ? refuse(f) : f.name + " is not a PNG, JPEG, GIF or WebP picture.")).filter(Boolean)
    setProblem(bad.join(" "))
    if (!bad.length) { w.add.reset(); setFiles(all) }
  }
  const view = (
    <>
      <FileInput input={input} label="Add pictures" accept={IMAGES} multiple onPick={take} />
      {problem && <Note tone="bad" role="alert" className="my-2">{problem}</Note>}
      {files.length > 0 && (
        <FormWindow title={files.length > 1 ? "Add " + files.length + " pictures" : "Add a picture"} line="They are saved with the project at once, as one revision, and placed where the cursor was." action={w.add.isPending ? "Saving..." : "Add to the page"}
          busy={w.add.isPending} error={w.add.error} onCancel={() => setFiles([])} onSubmit={async (v) => {
            const paths = await uploadTo(w, folder, files, "Added " + plural(files.length, "picture")).catch(() => undefined)
            if (!paths) return // the window says why, and keeps what was typed
            flushSync(() => setFiles([])) // nothing behind an open window takes the focus
            onDone(paths.map((p, i) => ({ src: from + p.slice(folder.length), alt: v["alt-" + i].trim() })))
          }}>
          <ul className="mt-3 grid gap-3">{files.map((f, i) => <OneImage key={i} f={f} i={i} />)}</ul>
        </FormWindow>
      )}
    </>
  )
  return { ask: () => input.current?.click(), take, view }
}

function OneImage({ f, i }: { f: File; i: number }) {
  const [url, setUrl] = useState("")
  useEffect(() => { const u = URL.createObjectURL(f); setUrl(u); return () => URL.revokeObjectURL(u) }, [f])
  return (
    <li className="flex flex-wrap items-start gap-3">
      {url && <img src={url} alt="" className="h-16 w-24 flex-none rounded border bg-control object-contain" />}
      <div className="min-w-[min(100%,12rem)] flex-1">
        <Label htmlFor={"alt-" + i} className="mb-1.5 text-small font-semibold">What {f.name} shows</Label>
        <Input id={"alt-" + i} name={"alt-" + i} required maxLength={200} autoComplete="off" aria-describedby={"alt-hint-" + i} />
        <p id={"alt-hint-" + i} className="mt-1 text-small text-muted">Read out to someone who cannot see it.</p>
      </div>
    </li>
  )
}

/** The picture on the card: banner.png in the project's folder. */
export function Banner({ w, path, url }: { w: Work; path: string; url?: string }) {
  const [problem, setProblem] = useState("")
  const [mine, setMine] = useState("") // while there is another one that came in between
  const save = (data: string) => w.add.mutate({ note: "New picture for the card", make: () => ({ [path]: data }) }, {
    onSuccess: () => setMine(""), onError: (e) => (e instanceof Replaced ? setMine(data) : setProblem(e.message)),
  })
  const put = async ([f]: File[]) => {
    setProblem("")
    if (f.type !== "image/png") return setProblem("The card's picture is a PNG file.")
    if (f.size > 256 << 10) return setProblem("The card's picture may be at most 256 KB, best 384 by 128 pixels.")
    save(await base64(f))
  }
  const art = "pixelated mb-2 w-full max-w-96 rounded-md border"
  return (
    <div className="mt-4 border-t border-line pt-3">
      <h3 className="mb-1.5 text-small font-semibold">Picture on its card</h3>
      {url && <img src={url} alt="The card's picture now" className={art} />}
      {mine ? (
        <Note tone="warn" role="alert">
          <p className="mb-2">Someone {url ? "saved the picture above" : "removed the picture"} meanwhile. Yours is not saved yet:</p>
          <img src={"data:image/png;base64," + mine} alt="Your picture" className={art} />
          <div className="flex flex-wrap gap-2">
            <Button type="button" variant="normal" size="sm" disabled={w.add.isPending} onClick={() => save(mine)}>Use yours instead</Button>
            <Button type="button" variant="plain" size="sm" disabled={w.add.isPending} onClick={() => setMine("")}>{url ? "Keep the one above" : "Leave it without"}</Button>
          </div>
        </Note>
      ) : !w.linked && <PickFiles label={url ? "Replace the picture" : "Upload a picture"} accept="image/png" busy={w.add.isPending} onPick={put} />}
      <p className="mt-1 text-small text-muted">Optional. A PNG file, best 384 by 128 pixels. It is saved at once.</p>
      {problem && <Note tone="bad" role="alert" className="mt-2">{problem}</Note>}
    </div>
  )
}
