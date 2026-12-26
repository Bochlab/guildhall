## What survives a rename?

Allow ten minutes to produce a first sketch. North Quay’s old chart had two forests, one with a child domain. The acquisition team supplies an inventory with unfamiliar names. In architecture work, a drawing is useful when its relationships survive a change of labels.

For example, replacing the label “West” with “East” leaves a branch-to-depot delivery route intact. Reversing the arrow changes who delivers. Apply the same test to account administration and file access. Keep the relationship labels in your diagram.

| ID | Machine | Domain and work |
| --- | --- | --- |
| A1 | guardian-app | deltasystems.local, root controller |
| A2 | beacon | hq.deltasystems.local, child controller |
| A3 | summit | hq.deltasystems.local, member hosting the release application |
| A4 | beacon-app | vortexindustries.local, root controller of the separate carrier forest |
| A5 | titan | vortexindustries.local, member supplying carrier invoices |

```diagram
alt: In the Delta forest, guardian-app serves the root. Beacon serves its HQ child domain, where summit is a member. In the separate Vortex forest, beacon-app serves the root and titan is a member.
Delta root (guardian-app) -> HQ (beacon): child
HQ -> summit: member
Vortex root (beacon-app) -> titan: member
```

A6. The forest roots have a two-way trust. The architecture board permits the invoice connector to send a business record from titan to summit. A separate forwarding service collects security records. No interactive carrier administration of the release service is approved. The trust diagram alone cannot tell you whether a network rule or an application permission exists.

## Inspect the boundary

```diagram
alt: The proposed policy permits invoices from the Carrier zone to the Freight zone over the connector. Both zones send logs to the Audit store. These arrows describe permitted flows.
Carrier zone -> Freight zone: invoice connector
Freight zone -> Audit store: logs
Carrier zone -> Audit store: logs
```

Sketch the authentication relationship separately from the allowed data flow. Label where you would ask for evidence about a change to an HQ global group and where you would ask whether a consignment left the yard. If your two answers are the same, explain what each service actually records.

Draw a second version with the names covered. Pair these machines with the corresponding functions on the earlier GOAD chart. Mark at least one conclusion that the pairing cannot justify.
