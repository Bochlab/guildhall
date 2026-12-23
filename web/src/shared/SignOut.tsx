import { ConfirmWindow } from "@/components/Window"

/** Asks before a sign-out drops work that is not saved: it may hold answers, so it does not stay for the next person. */
export default function SignOut({ titles, busy, error, onConfirm, onCancel }: { titles: string[]; busy: boolean; error?: string; onConfirm: () => void; onCancel: () => void }) {
  return (
    <ConfirmWindow title="Sign out and drop your unsaved changes?" action={busy ? "Signing out..." : "Sign out and drop them"} cancel="Stay signed in" safeFirst busy={busy} onConfirm={onConfirm} onCancel={onCancel}
      extra={error && <p role="alert" className="mt-3 text-small text-danger">{error}</p>}>
      <p>To keep them, stay and save them in the Forge. This tab has unsaved changes in:</p>
      <ul className="mt-1 list-disc pl-5">{titles.map((t, i) => <li key={i}>{t}</li>)}</ul>
    </ConfirmWindow>
  )
}
