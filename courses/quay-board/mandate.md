## Who should release freight?

Read the signed requirements before opening the log. Take ten minutes. Your task is to predict outcomes for three actors, so a later successful request cannot silently become the requirement.

| ID | Effective at 06:00 UTC | Authority |
| --- | --- | --- |
| B1 | duty.shah retains release authority | Dispatch manager |
| B2 | deputy.ito covers the second seat through the end of this shift | Signed relief roster |
| B3 | vendor.lane must continue invoice reconciliation only | Vendor contract |
| B4 | All changes require a recorded second approval. Do not disable a billing identity | Change board |

B5. These three accounts are in HQ. The global security group ReleaseClerks supplies release authority through the application’s local role. Invoice entry uses a separate group called InvoiceDesk. At 06:12 the owner attests that vendor.lane is still a member of InvoiceDesk. An older export of the application’s own exception list is dated last quarter. It includes a now-retired clerk. No current export accompanies the packet.

B6. The application keeps sessions open for up to eight hours. A role refresh takes place at new sign-in. The owner cannot confirm that any existing session has been terminated. Every release should have a signed dispatch receipt and an application transaction ID.

B7. A group maintainer can both edit ReleaseClerks and approve its change ticket. The second-person requirement exists on paper. The change board found no automated separation between those two functions.

## Make a prediction

Write one row per actor. For each, include the action, expected result, fresh or existing session, service that can verify it and one consequence of error. Include at least one request that should fail. Write an additional test of the approval process itself.

If you are tempted to close every account, calculate how many urgent consignments the two clerks can process in parallel in one hour, then check which work is actually authorized to stop. Keep that calculation for your executive briefing.
