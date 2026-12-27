## The desk is empty and the manifest is open

Mina can read the manifest on `castelblack` after signing in again. She still cannot edit it, as intended. Now dispatch has a different problem. At the relief desk, which staff share between sailings, the screen stays visible after someone steps away. The supervisor wants a five-minute screen saver timeout there. Mina's office workstation can keep its usual fifteen minutes. Which object should carry the difference?

In **Notebook**, use **Notes** for your evidence. Record the owner, scope and evidence for each decision. **Add to report** copies all notes to a private draft. You can edit it before sharing.

Allow five minutes for this page. Recall that the controller verifies Mina’s identity and the file server decides whether she can edit. Every exhibit in this Course is fictional. The story uses names from Game of Active Directory (GOAD), pinned at `74af01eb9916e524557b3e73f390cb670f403ea1`. The policies, partner arrangements, services, and records are classroom examples. Use the exhibits to make your predictions.

## Follow one setting to the desk

A **Group Policy Object** (GPO) holds settings that can be applied to users and computers. In Active Directory Domain Services (AD DS), the GPO's directory entry holds metadata, and the system volume (SYSVOL) share on domain controllers holds the policy files. A **link** associates the GPO with a site, a domain, or an organizational unit (OU). The same GPO can have several links. Editing its settings can affect every eligible target of those links.

Windows normally processes settings from local policy, site, domain, and then OUs from parent to child. Several eligible GPOs can contribute different settings. For a conflicting setting like the timeout in this exhibit, the later eligible setting normally wins. Among links at the same location, a smaller link-order number gives higher precedence. Check eligibility before comparing precedence. The link and the relevant user or computer section must be enabled. Security filtering uses permissions to read and apply policy, and a Windows Management Instrumentation (WMI) filter can limit policy based on facts about the destination computer.

```diagram
alt: For a relief computer, Windows normally considers local policy, then site policy, then North domain policy. It processes the parent Desks organizational unit before its child, Relief.
Local -> Site -> North domain -> Desks OU -> Relief OU
```

The diagram shows normal processing order for the relief computer. User settings ordinarily follow the user's own location. **Loopback** is a computer setting that changes how Windows selects user policy at shared computers. In **Merge** mode, Windows adds user settings from the computer's policy list after the user's usual list. In **Replace** mode, Windows uses the computer's list for user settings.

### Exhibit P1

Both desks are in the North domain, `north.sevenkingdoms.local`. Mina's user object is in Staff. Screen saver and screen saver password protection are already enabled. This table lists the only two policies that set the timeout. Both links and their relevant sections are enabled, and filtering passes.

| GPO and link | Setting |
| --- | --- |
| Staff Screen at Staff OU | User timeout of 15 minutes |
| Relief Screen at Relief OU under Desks | User timeout of 5 minutes |

The office computer is directly in Desks, with loopback off. The relief computer is in Relief, with loopback set to Merge. At the office, Mina gets fifteen minutes from Staff Screen.

Trace Mina at relief using the same exhibit. Write both candidate GPOs in processing order and name the winner. Then predict what Mina gets there if the relief computer has loopback off. Give one reason shortening the screen timeout cannot settle a file access ticket.

Read [Microsoft's Group Policy overview](https://learn.microsoft.com/en-us/windows-server/identity/ad-ds/manage/group-policy/group-policy-overview) for the two storage locations and [the loopback guide](https://learn.microsoft.com/en-us/troubleshoot/windows-server/group-policy/loopback-processing-of-group-policy) for the order in Merge and Replace.
