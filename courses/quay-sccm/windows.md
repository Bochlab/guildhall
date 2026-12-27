## Calculate when the desk could be interrupted

Two spare desks have an approved hour for maintenance. The draft update becomes mandatory overnight. Can the update finish before the desk returns to dispatch?

Allow five minutes. An **Available** software update deployment offers installation through Software Center. A **Required** deployment makes installation mandatory and has an installation deadline. Availability, deadline and the time a client can run the update answer different questions. Read the client's effective deadline when evaluating a recorded event. A device may cache update content ahead of its maintenance window.

Maintenance windows on device collections affect when clients run disruptive tasks. Check all applicable client windows. Overlapping applicable windows are treated as a single interval covering both. Separate windows stay separate. By default, software updates use Software updates windows if the client has them. If the only windows are All deployments, those can apply to updates. Check the effective client setting where the types are mixed.

### Keep the sailing plan beside the policy

A desk has Software updates windows at 01:00–01:40 and 01:30–02:10. Its effective interval is 01:00–02:10. Dispatch needs it back at 02:00. At 01:45, an update with a 25-minute maximum runtime fits the remaining technical interval. The same start leaves only 15 minutes until dispatch needs the desk, even before restart and a manifest check.

For a Required deployment, review the options that allow installation or restart outside a defined maintenance window after the deadline. Check both options. Clearing them alone gives no schedule protection to a client without an applicable configured window. Restart suppression can leave an update awaiting completion. Record who will confirm the restart, the post-restart update state and the application check. That business gate is an operations decision.

> [!TIP]
> Use the same date and time zone for the effective deadline, client windows and dispatch duty. A late client can still be evaluating an overdue deployment. For an allowed start, budget the maximum runtime and reserve time for restart and the service check.

Your turn. One desk has two non-overlapping Software updates windows, 00:30–00:50 and 01:00–01:25. The deadline has passed, both outside-window overrides are off and the update's maximum runtime is 30 minutes. Could it start automatically in either recorded window? Explain the effect of their gap, then [inspect client evidence](#validate).

Further reading [Microsoft's maintenance window rules](https://learn.microsoft.com/en-us/intune/configmgr/core/clients/manage/collections/use-maintenance-windows) and [Required update deployment settings](https://learn.microsoft.com/en-us/intune/configmgr/sum/deploy-use/manually-deploy-software-updates).
