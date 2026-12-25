import { Search } from "lucide-react"
import { Input } from "@/components/ui"

/** Where to type what a list is narrowed to. */
export function SearchBox({ label, placeholder = label, className = "", value, onChange }: { label: string; placeholder?: string; className?: string; value: string; onChange: (s: string) => void }) {
  return (
    <div className={`relative ${className}`}>
      <Search className="pointer-events-none absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-muted" aria-hidden />
      <Input type="search" aria-label={label} placeholder={placeholder} className="pl-8" value={value} onChange={(e) => onChange(e.target.value)} />
    </div>
  )
}
