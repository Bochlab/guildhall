## Choose the smallest recovery

The dispatch manager asks whether to restore yesterday's directory backup to recover from the membership incident. The directory is healthy, the affected group is known and the approved membership can be checked. What else would a restore roll back?

### Match the recovery to the failure

| Finding | Recovery to evaluate | Proof before reopening |
| --- | --- | --- |
| An unwanted membership in a healthy directory | Approved targeted correction, account handling and access verification | Roster, effective access and reconciled events |
| A bad Group Policy rollout | Restore the approved policy or scope and reverse any settings that persist | Effective policy and workload checks on pilot and comparison systems |
| An accidentally deleted directory object | Eligible object recovery through AD Recycle Bin, if enabled before deletion and still within its recovery window | Correct object, expected links, permissions and working access |
| Widespread directory failure or an identity control plane that cannot be trusted | Escalation to the approved Active Directory forest recovery plan | Trusted recovery sources, directory health and restored business workflows |

Restoring a deleted object and correcting membership in an existing group are different tasks. Forest recovery can roll back legitimate directory changes after its chosen backup point. Separately check application data, such as manifest files and version history, along with any need to reconcile dispatch records. A domain controller backup and a file server backup cover different systems.

### Rehearse the dependencies before the outage

Keep an inventory of domains, controllers, DNS, directory replication, **SYSVOL** (the shared folder holding policy files and scripts), and the **Flexible Single Master Operations** (FSMO) roles that assign certain directory operations to one controller at a time. Know which copies are trusted and where approved operators can get the necessary recovery materials when normal sign-in is unavailable. Protect the backups and retain versioned copies that can be reached independently of the affected directory. Prove restore by testing a trusted, compatible backup, including the appropriate system state or full server backup as the restore scenario requires.

In a forest-wide exercise, use an isolated recovery network to prevent contact with surviving or untrusted controllers. Plan for a writable controller in each domain in the forest from a trusted backup, starting with the forest root under the approved plan. Include access to **Directory Services Restore Mode** (DSRM) through the controlled process for offline directory maintenance. Verify the directory and DNS, SYSVOL and Group Policy, replication as controllers return under the recovery plan, time, audit collection and finally business access. The named recovery lead controls reconnection.

An operator suggests restoring a healthy controller because Mina can read but the editor cannot save. Pick a narrower first check. Then state what evidence would justify escalation to forest recovery and name one backup dependency you would test in isolation.

Further reading. [Active Directory forest recovery guide](https://learn.microsoft.com/en-us/windows-server/identity/ad-ds/manage/forest-recovery-guide/ad-forest-recovery-guide), [Choosing forest recovery backups](https://learn.microsoft.com/en-us/windows-server/identity/ad-ds/manage/forest-recovery-guide/ad-forest-recovery-determine-how-to-recover) and [Active Directory Recycle Bin](https://learn.microsoft.com/en-us/windows-server/identity/ad-ds/get-started/adac/active-directory-recycle-bin)
