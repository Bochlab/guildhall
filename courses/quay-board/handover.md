## Board order Q-72

Use only your newly launched GOAD-Mini rehearsal Range. Allow 50 minutes once it is ready. You must have the signed roster and your evidence ledger. The exercise maps HQ to the Vale OU in sevenkingdoms.local. Rehearsal identities have their own SIDs. The acquired forests, application and invoice system are outside this Range.

The board has signed a limited rehearsal of B1–B4 for the current shift. Change only direct membership of ReleaseClerks. No account state or policy changes. Do not touch the other exercise in Crownlands. Arrange a separate reviewer before you start. Without a reviewer, stop at the proposal and leave the practical pending.

## Before committing

> [!NOTE]
> If staff authorize a Reset, repeat the starting checks even if the earlier score and Debrief are still visible. Guildhall retains the best score. The directory returns to the start of the rehearsal. If the roster cannot be read or the snapshot failed, stop and ask for help before acting.

Open the Workstation in the browser with its displayed login. Start Windows PowerShell as administrator. Use these read-only checks to compare the controller with [record C2](#packet). Record the time, principal identifiers, group scope, membership and account states.

```powershell
hostname
Get-ADDomain | Select-Object DNSRoot
Get-ADGroup ReleaseClerks | Select-Object DistinguishedName,SID,GroupScope
Get-ADGroupMember ReleaseClerks | Select-Object Name,SID
'duty.shah','deputy.ito','vendor.lane' | ForEach-Object {
  Get-ADUser $_ | Select-Object SamAccountName,Enabled,SID
}
auditpol /get /subcategory:"Security Group Management"
```

Expect kingslanding, sevenkingdoms.local, a global group under OU=Vale and the roster in C2. Security Group Management must include **Success** so you can corroborate the change in the controller’s Security log. If a check differs or auditing is missing, stop. Allow directory services time after startup. Report a persistent mismatch to the lab owner. Leave policy unchanged.

## Obtain a second approval

Write the smallest change set in order. Explain how you protect the existing duty seat. Compare your proposal with [the mandate](#mandate). Record who approved this specific change and when before proceeding.

- **Standalone Course.** Follow the lab owner’s change approval process. No Campaign submission is required.
- **Assigned portfolio.** Draft the Q-72 proposal in **Report**. Copy the redacted proposal under **Scope and attribution** in Learn’s **Campaign assessment**. Keep earlier sections and choose **Submit portfolio**. Wait for explicit approval in **Latest shared feedback** and retain its timestamp.

## Carry out the review

1. Use Active Directory Users and Computers to make only the approved membership changes. Reopen the group. Compare with a second read in PowerShell.
2. Recheck the three accounts. In Event Viewer, filter the Security log for global group additions and removals. Match the target and member SIDs with your record and distinguish the actor. Preserve redacted findings.
3. Submit. Explain any failed Check before retrying. Use Hints after submission if needed. If audit evidence is unavailable, stop and ask for review. Never create artificial changes to fill a gap.

After passing, read the Debrief. Record unresolved application tests. A Reset discards your edits and local notes. Save your redacted record outside the Range before an agreed retry or final destruction.

**If assigned a portfolio**, your **Handover Checks** supply five Capstone points. Update **Report** with the observations and evidence references. Copy the redacted update to **Scope and attribution** and choose **Submit portfolio** again. Keep the submission receipt.

Ask the reviewer to confirm receipt and authorize cleanup before the session ends. Never keep a Range running past your reservation. If review is delayed, destroy the Range on time and arrange review from the saved copy.
