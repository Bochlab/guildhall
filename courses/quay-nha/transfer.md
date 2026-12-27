## Compare two quarterdeck handoffs

Allow 22 minutes. Work in pairs. For each card, privately predict the failed boundary, the next request to an owner and whether you would release the packet. Compare answers after writing them. One partner reads each record aloud while the other maps it to a row in the [morning case](#trace), then trade roles.

### T1 · Quarterdeck training, old receipt

Quarterdeck Training uses its own resource forest. Yard Scheduling supplies people from a partner forest over a two-way forest trust. At 06:50, the training registrar approved list Q-10 with 12 rows. An independent records clerk must attest to the archived list for the same edition before it can be used at the launch briefing.

| Exhibit | Evidence |
| --- | --- |
| T1a | Yard planner Lia, on duty, authenticates and is authorized by the Training Screen. The response displays Q-10 with 12 rows. The screen reads the published SQL view as its own account, `screen-service`. |
| T1b | The Copy Desk job reads the same view under a distinct account, `copy-service`. SQL returns Q-10 with 12 rows. Neither service is authorized to change the source records. |
| T1c | The records share admits the job’s write request from `copy-service`. Its applicable file grant on the existing `LaunchList.csv` permits Read. The file system records a denied Write data for that run. |
| T1d | The independent records clerk opens `LaunchList.csv` and records Q-09 with 12 rows. The job and the receipt name the same copy. |

Write a counterpart for each material role in the morning case. Include the roster authorizer, the account that views the portal, the two workload accounts, both file decision points and the archive reviewer. Mark which names changed and which relationships stayed the same. Identify the evidence that justifies a permission change, the exact scope and the owner you would ask to review it.

### T2 · Quarterdeck training, new policy review

At 07:08 the file owner issues a new effective-permission record. It explicitly supersedes T1c’s file grant for the current review. For `copy-service` on the same existing `LaunchList.csv`, the effective file grant now covers Read and Write data. The share still admits the write. All other policy and identity relationships remain as on T1. The archive clerk’s latest supplied receipt is still T1d. The record set contains no publisher run or independent readback since the new permission record.

Compare T2 with T1. Sketch the one grant relationship that changed. Predict the result of the earlier denied operation under the current grants, and label it as a prediction. Decide whether the earlier denial still describes current authorization. Write a separate sentence about what the supplied evidence supports for releasing Q-10. Name the next evidence you would request and from whom.

### Use relationships to make the comparison

Map **who acts → which operation → on which object → under whose authorization**. Names help you match up the rows. The relationship and the time of its evidence determine whether the previous reasoning still applies. If you reuse a diagnosis, cite the specific unchanged relationship. If you change it, give the before and after relationship and say which part of the decision it affects.

Trade sheets. Each partner should be able to point to the changed relationship and the missing or present evidence without relying on color or the diagram. Keep your own reasoning for [the replay decision](#briefing).
