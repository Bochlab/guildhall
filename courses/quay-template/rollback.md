## Read the change and rollback receipts

The reviewer has three candidate records. Decide which one demonstrates all the required outcomes. Allow five minutes to read them. Use the rest of the exercise time to write a recommendation.

### Exhibit C · Candidate observations

All receipts below claim F-East-1 and R3. They concern the same D1 and D2. Each cell records D1 read / update. An allowed update was observed on a disposable copy with the same fixture policy. The replay preserves D1 and D2 content markers. A recorded **deny** is a policy decision from a completed test. **Unavailable** means the observer obtained no decision.

| Receipt | Mina A1 | Ivo A2 | Sera A3 | Nell A4 |
| --- | --- | --- | --- | --- |
| C0 · Fresh baseline | Allow / Allow | Allow / Allow | Allow / Allow | Deny / Deny |
| C1 · Narrow candidate | Allow / Deny | Allow / Allow | Allow / Deny | Deny / Deny |
| C2 · Broad candidate | Deny / Deny | Allow / Allow | Deny / Deny | Deny / Deny |
| C3 · Partial retest | Allow / Deny | Allow / Allow | Allow / Deny | Deny / Unavailable |

C0 through C2 each used fresh role contexts. C3 used fresh contexts for the completed observations. Nell’s update observation timed out before authorization was evaluated. All four could read D2 in each receipt and the before-and-after D1 and D2 content markers matched. The case stipulates that no directory memberships changed in these four receipts.

### Exhibit U · Reversal rehearsals

Each proposed change needs a prior state, a named reversal owner and a rule for when to stop. In this case the document owner can authorize a reversal of the one D1 grant and the room custodian controls access to the exercise.

| Receipt | Rehearsal |
| --- | --- |
| U1 · Grant reversal | Saved D1 grant recorded before the change. The owner restored that grant in the exercise copy. A fresh comparison reproduced C0, including D2 reads and the starting content markers. The custodian left the copy on hold. |
| U2 · Unverified restart | A restart was reported. No recovered grant record, fresh access results or content comparison was supplied. |

Reversal restores the recorded baseline. Here the baseline includes an update grant the owner wants removed, so a successful reversal leads to a hold. The separately recorded room boundary and fixture checks still govern any later release. The scope of U1 is one resource’s permissions. Restoring a real domain controller would require its own Active Directory recovery plan and proof. [Microsoft Learn on recovery for a virtualized domain controller](https://learn.microsoft.com/en-us/windows-server/identity/ad-ds/manage/virtual-dc/restore-virtualized-domain-controller).

If a saved access context predates a change, its results answer a question about that old context. If a test returns unavailable, identify what stopped it and request a fresh receipt with the same actor, resource and action. A baseline comparison and a target-policy comparison answer different questions.

Choose a C receipt and a U receipt. State a trigger to pause or reverse, the owner who acts, and what evidence would let the exercise proceed again. Then [make a release decision](#change-practice).
