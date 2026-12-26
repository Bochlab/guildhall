## Rehearse the sign-off

The next sailing is at risk if dispatch cannot safely update its working copy. The recovery lead needs a decision before reopening the service. Which checks have to succeed, who can call a hold, and when does the recovery clock stop?

A **recovery time objective** (RTO) is the target elapsed time to recover the agreed service. A **recovery point objective** (RPO) is the maximum acceptable age of the recoverable data, expressed as time before disruption. Set them with the service owner and record the clock boundaries in the plan. For this drill, dispatch can coast on its controlled paper process for 60 minutes. More than 15 minutes of missing manifest updates could exceed what the crew can safely reconcile before reopening. Use these fictional limits only for this exhibit.

### Work through the first card

For this paper exercise, disruption and the recovery clock start at 08:00. The same clock is used for every entry. The latest trusted manifest copy is from 07:50. The restore tool reports “complete” at 08:31. Rights, dispatch workflow, audit and the owner's acceptance are verified at 08:49.

Elapsed time is 49 minutes and the recoverable copy is 10 minutes old at disruption. Both results fit the drill's targets. Identify the potential ten-minute gap and list what evidence dispatch would keep to show that it reconciled the intervening records.

### Decide on the second card

The second mock run has the same targets and starts at 08:00. The latest trusted copy is from 07:39. The restore tool finishes at 08:42. The lead's edit succeeds and Mina's read succeeds, but her write test is missing. The collector is silent for the staging controller. The incident lead asks for sign-off at 08:55.

Work alone for three minutes. Record the two objective results or mark them indeterminate, name the two missing proofs, and write a one-sentence recommendation to the incident lead. Then name the person or role responsible for each follow-up.

### Capture what the next team needs

Assign a recovery lead, technical operator, evidence recorder and service owner. Keep a timestamped decision log with the trusted recovery point, restoration method, scope, observed results, deviations, remaining risk and named owners. A missed target needs a documented decision about extending the fallback or arranging an approved alternate recovery. Rerun failed checks after correction and use the new time when you assess the result.

Further reading on planning and initial isolation. [Active Directory forest recovery procedures](https://learn.microsoft.com/en-us/windows-server/identity/ad-ds/manage/forest-recovery-guide/ad-forest-recovery-guide)
