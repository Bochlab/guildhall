## Count the people behind the approvals

The ferry operator asks for two independent reviews before rolling out the Dispatch Portal. The register lists a separate owner for the desk policy and for certificate templates. An effective-rights summary lists a shared duty group. Can the operator rely on the two reviews as independent?

Allow six minutes for this page and another ten for your written decision. Use the following synthetic graph. Every arrow has a named relationship.

### Exhibit G1

```diagram
alt: Platform Duty can edit the Relief Screen Group Policy Object, which applies to relief desks. The same group can edit the Portal TLS template, which sets issuance rules for Quay Issuing CA.
Platform Duty -> Relief Screen GPO: edit settings
Relief Screen GPO -> Relief desks: policy scope
Platform Duty -> Portal TLS template: edit policy
Portal TLS template -> Quay Issuing CA: issuance rules
```

The top branch shows the group can edit the relief policy already linked to the relief desks. The lower branch shows it can edit the template configured for issuance by Quay Issuing CA. Those changes influence future issuance under that template. Authority to edit a template gives only the edge labeled in the exhibit. CA administration and key custody have separate owners in this case.

| Exhibit record | What it says |
| --- | --- |
| G1a, change plan | Desk Policy and Certificate Policy teams own separate approvals. Relief desks must lock after five minutes. Portal certificates should be Server Authentication only. |
| G1b, paired rights summaries | The same Platform Duty group has standing edit rights on both configurations. Active group membership and approval records have been withheld. |
| G1c, scope summaries | Relief Screen is linked at Relief. The template is available for issuance at Quay Issuing CA. Client Results and issued certificate records are absent. |

### Question the assumption

**Privilege concentration** means the same principal or set of people holds authority across controls that the organization treats as independent. In this case the risk follows the shared operator role. A mistake in how standing rights are assigned, or an exception granted once to the group, can affect both controls. A policy owner may assume desk protection is stable while a certificate owner independently assumes issuer rules are tightly governed. Both assumptions depend on one group being scoped and supervised as intended.

The arrows show configuration authority and dependencies, with distinct consequences. Applied GPO settings shape what happens at relief desks. An issued certificate shapes what clients may accept under their validation policy. Neither branch supplies an observed change record. Job titles do not settle who can edit, and the ability to edit does not settle who can approve.

Start on the desk branch. State one fact from G1b, one condition that must hold for a setting change to affect a desk, and the destination report that would show it. Now trace the certificate branch using the same three-part form.

### Give the owner a decision

Write 120–180 words for the ferry operator. Identify the shared authority and one business consequence on each branch. State whether the exhibits establish independence of approval or demonstrate a change taking effect. Ask for one record that can resolve each uncertainty. Propose a split in standing edit roles, with review by someone who's independent of the changes, and name an owner. For proposed verification, name one expected result and one protected boundary per branch.

Use [the optional review template](#review-sheet) to organize the handover. In [Microsoft's enterprise access model](https://learn.microsoft.com/en-us/security/privileged-access-workstations/privileged-access-access-model), look for how control-plane privileges affect downstream systems.

### Authority review

Bound any recommendation by who could act, on which objects and during what approved period. Where a name or time is missing, say so and propose a condition for proceeding. Consider a competing explanation for the apparent overlap in authority. Which observation would distinguish it?

Draft the memo in **Report**. **If assigned a portfolio**, copy your redacted memo from **Report** under **Authority review** in **Campaign assessment**. Your reviewer awards three points for scope, three for claims tied to G1, two for the alternative and two for a feasible decision. Keep the earlier sections and choose **Submit portfolio**. This memo concerns the supplied graph. The recovery exercise has its own approval.
