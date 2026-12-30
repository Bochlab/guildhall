import { Link } from "react-router"
import { minute } from "@/lib/format"
import { Badge, Button, EmptyState, PageHeader, ReadState } from "@/components/ui"
import { Content, useDependencies } from "./Content"

export function Images() {
  return <Content section="Images and templates" />
}

export function Ansible() {
  return <Content section="Ansible" />
}

export function Jobs() {
  const list = useDependencies()
  const jobs = (list.data ?? []).filter((d) => d.build === "building" || d.installedAt)
    .sort((a, b) => Number(b.build === "building") - Number(a.build === "building") || (b.installedAt ?? "").localeCompare(a.installedAt ?? ""))
  return <>
    <PageHeader title="Jobs" line="Current template builds and the last installation Guildhall recorded for each version.">
      <Button asChild variant="primary"><Link to="/admin/library">Find a template</Link></Button>
    </PageHeader>
    <ReadState query={list} what="builds and installs" />
    {list.isSuccess && !jobs.length && <EmptyState title="No builds or installs yet">Start with a template or add a role or collection under Ansible.</EmptyState>}
    {!!jobs.length && <ul className="panel rows">{jobs.map((d) => <li key={d.id}>
      <Link className="way" to={d.kind === "template" ? "/admin/library" : "/admin/library/ansible"}>
        <span className="min-w-0 flex-1 [overflow-wrap:anywhere]">{d.name} {d.version}</span>
        {d.build === "building" ? <Badge tone="warn">Building</Badge> : <span>Installed {minute(d.installedAt!)}</span>}
      </Link>
    </li>)}</ul>}
  </>
}
