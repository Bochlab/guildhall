import { Monitor, Network as NetworkIcon, Terminal } from "lucide-react"
import type { Network, VM } from "@/api/types"
import { shortHost } from "@/lib/theme"

/** A network: VLAN boxes of VM cards, then its firewall rules. live: the VMs of a Range, with power and addresses. */
export function NetworkMap({ vms, network, live, wide }: { vms: VM[]; network: Network; live?: boolean; wide?: boolean }) {
  const vlans = new Map<number, VM[]>()
  for (const vm of vms.filter((v) => !v.router)) vlans.set(vm.vlan, [...(vlans.get(vm.vlan) ?? []), vm])
  return (
    <>
      <h3 className="section-title mt-5 mb-2">Network</h3>
      <p className="mb-2 text-small text-muted">
        Router {vms.find((v) => v.router)?.template} · inter-VLAN default {network.interVlanDefault}
      </p>
      <div className={`flex flex-wrap items-start gap-3.5 rounded-md border border-dashed border-border p-3.5 ${wide ? "" : "flex-col items-stretch"}`}>
        {[...vlans].map(([vlan, vms]) => (
          <section key={vlan} className="min-w-[min(100%,230px)] flex-1 rounded-md border border-border bg-control" aria-label={`VLAN ${vlan}`}>
            <header className="flex items-center gap-2 border-b px-2.5 py-1.5 text-small font-semibold text-muted"><NetworkIcon className="size-3.5" aria-hidden />VLAN {vlan}</header>
            <ul>
              {vms.map((vm) => (
                <li key={vm.name} className={`flex items-start gap-2.5 border-b border-line px-2.5 py-2 last:border-0`}>
                  <OSTile template={vm.template} />
                  <div className="min-w-0 flex-1">
                    <b className="[overflow-wrap:anywhere]" title={vm.hostname}>{shortHost(vm.hostname)}</b>
                    {vm.workstation && <span className="ml-1.5 rounded border border-accent px-1.5 text-count text-accent">Workstation</span>}
                    <div className="text-small [overflow-wrap:anywhere] text-muted">{vm.template}</div>
                    <div className="text-small text-muted"><span className="font-mono">{vm.ip ?? `.${vm.ipLastOctet}`}</span> · {vm.cpus} CPU · {vm.ramGB} GB</div>
                    {live && <div className="mt-0.5 flex items-center gap-1.5 text-small text-muted"><span className={`dot ${vm.poweredOn ? "" : "off"}`} aria-hidden />{vm.poweredOn ? "Powered on" : "Powered off"}</div>}
                  </div>
                </li>
              ))}
            </ul>
          </section>
        ))}
      </div>
      {network.rules.length > 0 && (
        <ul className="mt-2.5 grid gap-1 text-small" aria-label="Firewall rules">
          {network.rules.map((r) => (
            <li key={r.name}>
              <span className={r.action === "ACCEPT" ? "text-green" : "text-danger"}>{r.action}</span> VLAN {r.vlanSrc} to {r.vlanDst}, {r.protocol} {r.ports}
              <span className="text-muted"> · {r.name}</span>
            </li>
          ))}
        </ul>
      )}
    </>
  )
}

/** A VM's system as a small tile: Windows, Linux, or the router. */
function OSTile({ template }: { template: string }) {
  const win = /^win/i.test(template)
  return (
    <span className={`grid size-7 flex-none place-items-center rounded-md bg-active ${win ? "text-blue" : "text-violet"}`} title={template} aria-hidden>
      {win ? <Monitor className="size-4" /> : <Terminal className="size-4" />}
    </span>
  )
}
