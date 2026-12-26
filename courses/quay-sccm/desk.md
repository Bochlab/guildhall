## The relief desk has forty-five minutes

At North Quay Ferries, the relief desk takes over the sailing manifest if the ramp desk goes down. The fleet maintenance board has offered a short overnight period for a Windows update. A reviewer sees that the rollout targets a collection called Night Wave. Is that enough to say the relief desk can return to service on time?

In **Notebook**, use **Notes** for your evidence. Record the operator, effective window and evidence for your decision. **Add to report** copies all notes to a private draft. You can edit it before sharing.

Allow five minutes here. Bring basic Windows and networking knowledge and be able to distinguish a domain account, a group and a computer. This elective follows the first four North Quay Courses and can also be taken independently. Allow two 75-minute classes and about 45 minutes of independent work. In the first class, decide who may act and which devices are targeted. In the second, use client and operations records to decide whether the rollout can expand.

## Locate the evidence

SCCM stands for System Center Configuration Manager, an earlier product name. This Course uses Microsoft's current name, **Configuration Manager**. A site coordinates management. A client is software on a managed device that receives policy, evaluates updates and reports state. A site database stores management records.

| Host in the pinned inventory | Role in the topology |
| --- | --- |
| DC | Domain controller for `sccm.lab` |
| MECM | Configuration Manager host |
| MSSQL | Structured Query Language (SQL) Server host |
| CLIENT | Managed endpoint used as the model for the first pilot record |

The inventory puts all four hosts in `sccm.lab`. North Quay's ferry terminals, staff, permissions, update identifiers and records are fictional. The first pilot device in the packet represents CLIENT. The other endpoint names let us reason about a fleet and do not represent additional hosts in the lab. Work from the supplied packet in the fixed secure room.

```diagram
alt: The site sends policy toward a managed client. The client reports state toward the site. The dispatch supervisor checks the business service at the endpoint.
Site -> Managed client: update policy
Managed client -> Site report: client state
Managed client -> Dispatch check: service readiness
```

A site record can show the site received a status. A dispatch supervisor checks whether the manifest opens and whether the desk can take over.

## Route the first question

A supervisor asks whether changing the operator's Windows account will make the pilot update run. Begin by asking who created the deployment and what the target client's policy says. These questions belong to the Configuration Manager administrator and the endpoint evidence, respectively.

Your turn. The site report says an update succeeded, but the ramp desk still cannot load the manifest. Name the person who can confirm readiness and one record that would help them. Then [trace the administrator's authority](#roles).

Topology reference [DreadGOAD SCCM data at the pinned commit](https://github.com/Dreadnode/DreadGOAD/blob/b67716870bc69a1bc86f29f4afbcf6ff40d278dc/ad/SCCM/data/config.json).
