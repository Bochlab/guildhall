## Find the owner on each side

Noor’s manager can confirm her dispatch assignment. Who decides whether that assignment is sufficient to read the academy’s roster?

**Active Directory Domain Services** (AD DS) keeps accounts, groups and computers in a directory. A **domain** organizes records and provides sign-in services through its **domain controllers**. A **forest** contains one or more domains that share a directory structure and configuration. A forest trust lets authentication be evaluated across forests in the configured direction. The system that holds a resource still controls which authenticated identities may perform which actions.

## The pinned NHA inventory

NHA is Ninja Hacker Academy in DreadGOAD. In the pinned inventory, `ninja.hack` and `academy.ninja.lan` are independent forest roots with a two-way forest trust. The controllers are `dc-vil` and `dc-ac`, respectively. Within the Academy forest are `web` (Internet Information Services, or IIS), `sql` (SQL Server), and `share` (a member server). The names are shown here with their domain membership. [Pinned NHA data](https://github.com/Dreadnode/DreadGOAD/blob/b67716870bc69a1bc86f29f4afbcf6ff40d278dc/ad/NHA/data/config.json) · [Pinned NHA role inventory](https://github.com/Dreadnode/DreadGOAD/blob/b67716870bc69a1bc86f29f4afbcf6ff40d278dc/ad/NHA/data/inventory).

```diagram
alt: The roots ninja.hack on dc-vil and academy.ninja.lan on dc-ac have a two-way forest trust. The web, sql and share computers are members of academy.ninja.lan.
ninja.hack (dc-vil) -- academy.ninja.lan (dc-ac): forest trust
academy.ninja.lan (dc-ac) -- web and sql: members
academy.ninja.lan (dc-ac) -- share: member
```

The lines record the trust and domain membership. In particular, the similar names leave `academy.ninja.lan` a separate forest, with its own controller and resource-side owners.

## Apply the distinction at the ferry academy

The ferry operator uses the Ninja forest and the academy uses the Academy forest in this fictional overlay. All people, assignments, applications, service identities, grants and receipts in the case are synthetic. Use them as stipulated classroom facts.

Suppose an operator instructor’s account authenticates to the academy portal after her assignment expires. Dispatch Staffing can confirm the end of the appointment. Academy Training Records decides who may see roster data, and Academy Web applies that decision in the portal. An accepted identity leaves the entitlement question open.

Now compare two lines in a possible handoff. “The operator confirmed Noor is on duty” is one claim. “The portal allowed Noor to view the current batch” is another. Write who owns the policy and what observation could substantiate each claim. Use [the boundary check](#boundary-check) when ready.

Further reading on the directory model and cross-forest identity. [Microsoft Learn on the AD DS logical model](https://learn.microsoft.com/en-us/windows-server/identity/ad-ds/plan/understanding-the-active-directory-logical-model) · [Microsoft Learn on forest design and administrative separation](https://learn.microsoft.com/en-us/windows-server/identity/ad-ds/plan/mapping-design-requirements-to-forest-design-models).
