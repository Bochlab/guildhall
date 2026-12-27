## The relief crew needs a decision

At 14:12 on 17 June, North Quay Ferries gets a ticket marked “badge approved.” The relief clerk is due at the manifest desk at 15:00. The clearance officer wants to know whether she can trust the badge record and whether existing staff can keep working. You are the evidence reviewer. Your first job is to decide what the ticket establishes.

In **Notebook**, use **Notes** for your evidence. Record your first badge decision and the evidence that could change it. **Add to report** copies all notes to a private draft. You can edit it before sharing.

### Where the case takes place

GOAD stands for Game of Active Directory. In the pinned DreadGOAD lab, the first forest contains the root domain `sevenkingdoms.local` with domain controller kingslanding and the child domain `north.sevenkingdoms.local` with controller winterfell and member server castelblack. A second forest contains `essos.local` with controller meereen and member server braavos. [DreadGOAD GOAD topology data](https://github.com/Dreadnode/DreadGOAD/blob/b67716870bc69a1bc86f29f4afbcf6ff40d278dc/ad/GOAD/data/config.json)

```diagram
alt: The Seven Kingdoms forest contains the North child domain. Castelblack is a member of North. Braavos belongs to the root domain of the separate Essos forest.
Seven Kingdoms root -> North child: same forest
North child -> castelblack: member
Essos root -> braavos: member
```

The ferry company, staff, issuers, trust decisions, patch receipts and records are a fictional overlay. The overlay places the manifest service on castelblack. Harbor Issuer and Standby Issuer represent enterprise certification authorities for the first forest. The review concerns the first forest's North Quay service.

### Give each decision to its owner

Active Directory Domain Services (AD DS) provides accounts, groups and domain sign-in. Active Directory Certificate Services (AD CS) provides part of the public key infrastructure (PKI). A certification authority (CA) signs certificates that bind a public key to identity or purpose information. A verifier can check that signature and the chain to a trusted issuer, then assess the certificate's purpose and status. An application that relies on the result still decides what the recognized identity may do.

The authorization rules for this sailing grant **Dispatch Readers** access to view the manifest. **Safety Release** can also approve its release. New relief staff need read access. An already-approved supervisor can read from the staffed desk and relay the information under the signed continuity roster. The fallback expires at 16:00 and leaves release decisions with the usual approver.

| Desk record | What the reviewer can establish |
| --- | --- |
| Badge intake marked received | The badge desk accepted the work item |
| CA disposition and issued certificate record | What the issuer decided and signed |
| Controller sign-in result | What the controller accepted for that attempt |
| Manifest access decision | Whether the application permitted the action |

A “badge approved” ticket is a desk record. Ask for the issuer's disposition by issuer and request ID, then for a controller and application result tied to the intended account and time.

### Try the first call

In five minutes, write a one-sentence reply to the clearance officer. Name the missing record required to distinguish “badge requested” from “badge issued.” Name the permitted sailing action and the stronger action you need to verify remains restricted. Then [open the case file](#case-file).

Bring basic Windows, network naming, and the ability to distinguish a user account from a group. The first four North Quay Courses cover these prerequisites. The schedule uses two 75-minute classes and 40 minutes of independent work. Class 1 covers the desk through enrollment and its practice check. Class 2 covers account binding through the transfer cases. The independent work is the [decision memo](#decision) and [cumulative quiz](#final). The [revision cards](#cards) and [optional evidence template](#sheet) can accompany either class. In the fixed secure room, reason from the exhibits on these pages. Printed exhibits can support offline practice.

For the difference between certificates, issuers and use cases, see [Microsoft Learn's AD CS overview](https://learn.microsoft.com/en-us/windows-server/identity/ad-cs/active-directory-certificate-services-overview).
