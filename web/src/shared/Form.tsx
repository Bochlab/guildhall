import { useMutation, useQueryClient } from "@tanstack/react-query"
import { Eye, EyeOff } from "lucide-react"
import { useEffect, useState, type ChangeEventHandler, type FormEvent, type ReactNode } from "react"
import { Button, Input, Label, Note } from "@/components/ui"

export type Field = { name: string; label: string; type?: string; autoComplete?: string; hint?: string }

/** The login-style page: the art on the left and a System window with the form on the right. */
export function FormPage(props: {
  title: string
  intro?: ReactNode
  fields: Field[]
  submit: string
  onSubmit: (values: Record<string, string>) => Promise<unknown>
  invalidates: string[]
  /** Shown between the intro and the fields, such as where to find a token. */
  before?: ReactNode
  /** Shown after the fields, as part of the form. */
  after?: ReactNode
  /** Shown below the form, such as another way to sign in. */
  footer?: ReactNode
}) {
  const qc = useQueryClient()
  const m = useMutation({
    mutationFn: props.onSubmit,
    onSuccess: () => props.invalidates.forEach((k) => qc.invalidateQueries({ queryKey: [k] })),
  })
  const submit = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault()
    m.mutate(Object.fromEntries(new FormData(e.currentTarget)) as Record<string, string>)
  }
  return (
    <SystemPage title={props.title}>
      {props.intro && <p className="text-small text-muted">{props.intro}</p>}
      {props.before}
      <form onSubmit={submit}>
        {props.fields.map((f) => <FormField key={f.name} {...f} />)}
        {props.after}
        {m.isError && <Note tone="bad" role="alert" className="mt-3">{m.error.message}</Note>}
        <Button type="submit" disabled={m.isPending} className="mt-5 h-11 w-full">
          {props.submit}
        </Button>
      </form>
      {props.footer}
    </SystemPage>
  )
}

/** A page that stands alone (login, setup, an invitation): the art over the whole height, and the System window beside it. */
export function SystemPage({ title, children }: { title: string; children: ReactNode }) {
  useEffect(() => { document.title = `${title} - Guildhall` }, [title])
  return (
    <main className="gate">
      <div className="gate-art">
        <img src="/art/hero-login.png" alt="" />
        <p className="brand"><b>Guildhall</b></p>
        <p className="call">Launch a Range.<br /><em className="grad-text not-italic">Level up.</em></p>
        <p className="max-w-md text-lead max-md:hidden">Your organization's cyber ranges, ready when you are.</p>
      </div>
      <div className="grid min-w-0 grid-cols-[minmax(0,1fr)] place-items-center px-4 py-6 md:p-10">
        <section className="window w-full max-w-sm" aria-labelledby="sys-title">
          <p className="bar">System</p>
          <div className="p-5">
            <h1 id="sys-title" className="mb-1">{title}</h1>
            {children}
          </div>
        </section>
      </div>
    </main>
  )
}

/** One labelled input. A password's characters can be shown. */
export function FormField({ label, hint, type = "text", ...input }: Field & { defaultValue?: string; value?: string; placeholder?: string; readOnly?: boolean; required?: boolean; onChange?: ChangeEventHandler<HTMLInputElement> }) {
  const [shown, setShown] = useState(false)
  const { name } = input
  const secret = type === "password"
  return (
    <div>
      <Label htmlFor={name} className="mt-3.5 mb-1.5 text-small font-semibold">{label}</Label>
      <div className="relative">
        <Input id={name} type={secret && shown ? "text" : type} required {...input}
          aria-describedby={hint ? `${name}-hint` : undefined} className={`${secret ? "pr-9" : ""} ${input.readOnly ? "text-muted" : ""}`} />
        {secret && (
          <button type="button" className="absolute top-1/2 right-1.5 grid size-7 -translate-y-1/2 place-items-center rounded text-muted hover:text-ink"
            aria-label={shown ? "Hide characters" : "Show characters"} aria-controls={name} aria-pressed={shown} onClick={() => setShown(!shown)}>
            {shown ? <EyeOff className="size-4" aria-hidden /> : <Eye className="size-4" aria-hidden />}
          </button>
        )}
      </div>
      {hint && <p id={`${name}-hint`} className="mt-1 text-small text-muted">{hint}</p>}
    </div>
  )
}
