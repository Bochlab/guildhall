## Follow one client through the update

The console reports that a pilot is on track. The endpoint has downloaded its content. Which evidence would let dispatch use the desk again?

Allow five minutes. A client can receive policy, determine that an update is required, cache content, enforce the update and report state at different times. The Windows Update Agent (WUA) performs the update scan. A scan can say whether an update applies and is needed. Installation can leave a restart pending, and client state can reach the site later. Dispatch tests the manifest workflow after the device is back. A successful install says little about that workflow on its own.

| Question | Evidence source to look for |
| --- | --- |
| Did the client evaluate the policy for this deployment? | `UpdatesDeployment.log` on the client |
| Did the Windows Update Agent search or scan? | `WUAHandler.log` on the client |
| Which windows did the client evaluate? | `ServiceWindowManager.log` on the client |
| What happened to download or installation? | `UpdatesHandler.log` on the client |
| Is a restart pending or coordinated? | `RebootCoordinator.log` on the client, then operating system boot evidence |
| What state did the client report? | `StateMessage.log` on the client, then check when the site received it |
| Can the desk serve dispatch? | Supervisor's observed manifest check |

### Join records by device, update and time

At 01:20, the client on TEST-5 records installation requiring restart for update U-19. The 01:24 site snapshot still shows that update as in progress. Validate the device and update identifiers and compare times. The site snapshot can be consistent with the client record. To clear the desk after the update, attach a later boot record, a fresh update result and the manifest test. A boot timestamp alone cannot tie a restart to U-19. A state message marked sent leaves the site receipt to be verified.

If a device shows no recent report, record the last confirmed stage and the missing observation. Treat a collection-level total as a lead. Drill down to the pre-agreed roster before taking a percentage or a color as sufficient evidence.

Try another. TEST-5 shows a successful scan for U-19 but there is no deployment evaluation record for that device. Write the most specific conclusion you can make about the scan, then name one record that could confirm that the client evaluated its assignment. Go to [the schedule and pilot evidence](#pilot).

Further reading [Microsoft's log file reference](https://learn.microsoft.com/en-us/intune/configmgr/core/plan-design/hierarchy/log-files) and [software update monitoring](https://learn.microsoft.com/en-us/intune/configmgr/sum/deploy-use/monitor-software-updates).
