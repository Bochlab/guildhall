## Pilot one change with a way back

A Microsoft baseline recommends security settings for a particular product and release. Dispatch has desktops, member servers and domain controllers. A colleague wants to import a baseline and link it at the domain root. Which computers should receive the first setting and how would you tell that it reached them?

### Compare before you import

Record product, build, role, Microsoft baseline release and the current effective configuration. Microsoft's **Security Compliance Toolkit** provides baselines and comparison tools such as Policy Analyzer. Compare intended settings against existing policies, choose the applicable role baseline and record each deviation with its reason, owner and expiry or review date. A baseline gives you a reference for changes and future drift checks.

A **Group Policy Object** (GPO) contains configuration. A link to a site, domain or OU, along with policy processing, determines which accounts or computers can receive it. Find the right user or computer half, then check inheritance, link order, Read and Apply Group Policy permissions, and any Windows Management Instrumentation (WMI) filter. At the target, the Group Policy Results report or `gpresult` shows the resultant policy. Use the right computer or user scope and verify the effective setting and application behavior too.

### Build a gate for the next cohort

| Step | Pilot evidence |
| --- | --- |
| Capture and approve | Record GPO settings, links, filters and scope. Preserve the prior GPO backup and effective baseline. Name the owner, change window and rollback trigger. |
| Limit scope | Use a representative test cohort with a dedicated pilot link or narrowly scoped permissions. Stage one change at a time. Include a comparison machine outside the pilot. |
| Check and decide | Verify the policy result on both sides of the boundary. Run representative reader, editor, admin and scheduled service checks that the setting could affect. Include the busy shift or scheduled cycle before expanding. |
| Roll back if needed | Stop expansion, restore the planned scope or settings, and verify the resulting policy and workload again. Some changes can persist after unlinking, so test reversal before counting on it. |

Worked example. An incoming NTLM audit setting is meant for pilot **member servers**. A report for a dispatch workstation carries no evidence that the server applied that computer policy. Check one named pilot server and one outside the cohort, then exercise the intended workload and confirm that its event reaches the collector. Domain-controller policies belong to a separate role-appropriate rehearsal.

Now a pilot server shows the intended winning GPO and the comparison server shows the prior configuration. The pilot's night export fails. Decide whether to expand, identify what you would preserve before reversing, and specify the checks that would show recovery.

Further reading. [Security Compliance Toolkit](https://learn.microsoft.com/en-us/windows/security/operating-system-security/device-management/windows-security-configuration-framework/security-compliance-toolkit-10), [Group Policy processing](https://learn.microsoft.com/en-us/windows-server/identity/ad-ds/manage/group-policy/group-policy-processing), [GPO backups](https://learn.microsoft.com/en-us/powershell/module/grouppolicy/backup-gpo?view=windowsserver2025-ps) and [Resultant policy with gpresult](https://learn.microsoft.com/en-us/windows-server/administration/windows-commands/gpresult)
