North Quay Ferries rehearses an access change before the holiday rota. The group is empty again. A colleague opens the monitoring console, points to a green connection indicator and says, “Everyone on duty must have seen the change.” Which part of that statement can you defend?

In **Notebook**, use **Notes** for your evidence. Record the two clocks and the claims each observation can support. Choose **Add to report** to copy all notes into your private **Report**. Your Range work is graded through the Course.

Allow **15 minutes** for this investigation, **6 minutes** for the [decision questions](#decide) and **35 minutes** in the [Range](#receipts) once it is ready. Come prepared to distinguish a group from a member and to read a Windows Security event. Use the [correlation card](#reference) while you work.

## How a change reaches the desk

A Windows domain controller records security events according to its audit policy. With successful security group management auditing enabled, adding a member to a security-enabled global group produces event **4728**. Removing a member produces **4729**. A group can be empty when you read it even though both events occurred a minute earlier.

An **agent** on the controller subscribes to selected events. A **manager** receives them and evaluates rules. Wazuh calls the result an **alert** when a qualifying rule generates one. A separate delivery service might forward that alert to a human. Any of those steps could introduce delay.

```diagram
alt: The controller records a group change. The Windows agent forwards the event to the Wazuh manager. A separate notification route would need evidence of delivery to the duty desk.
Windows log -> Agent: Selected event
Agent -> Manager: Forwarded record
Manager -> Duty desk: Needs receipt
```

The GOAD-Mini exercise places the sensor on the controller and a Wazuh 4.14 manager on Ubuntu. You can compare the Security log with selected fields from the manager’s alert file. There is no notification service in this copy. A live connection can carry a heartbeat even if an event subscription selects the wrong channel.

## Read a pair of records

An event ID names a kind of activity. A **record number** identifies one entry within a particular log history. Another machine can have the same number. Even on one machine, start a new comparison if a log was cleared or restored. A **security identifier** (SID) distinguishes one group or account from another using the same display name.

Consider these fictional records from a single uninterrupted Security log on one controller. The times use Coordinated Universal Time (UTC). Staff verified that the two clocks agreed to within one second. The manager retained the source record and its original time. The operator account O requested each change. M identifies the disabled member and G identifies the global group. Each letter stands for a distinct SID that stays the same across both rows.

| Windows record | Event and membership | Source time | Manager alert time |
| --- | --- | --- | --- |
| 832 | 4728 · M added to G | 09:00:04 | 09:00:08 |
| 845 | 4729 · M removed from G | 09:00:12 | 09:00:15 |

In the first record, which account belongs in the incident report as the actor? Windows calls the requesting account the **subject**. Record O as the actor and M as the affected member. A disabled account can be added to a group without signing in. The two records identify an operator account. Identifying the person behind that account requires further evidence.

Subtract the two Windows times first. Membership lasted about eight seconds. Subtracting the alert times gives seven seconds between alerts. Why the difference? The first entry took about four seconds to reach the alert stage and the second about three. With imperfect clock alignment, neither number is an exact transport measurement.

In this release, Wazuh labels the first match with rule **60141** and the second with **60142**. A rule can match many records. Use the original computer, channel, record number and time to find the pair. Then check the event, group and member.

> [!TIP]
> A log can include many unrelated records between 832 and 845. A gap in this filtered result cannot by itself establish lost telemetry.

## Challenge the sign-off

The service owner requires a **human acknowledgement within 60 seconds of removal**. A message gateway says it accepted a notification at 09:00:45. No acknowledgement is attached. Work out the deadline and decide what to request next.

The deadline is 09:01:12. A gateway record shows progress along the route. Ask for a dated acknowledgement from the assigned responder tied to record 845. Keep the response target open while that evidence is missing. If a correctly linked acknowledgement arrives at 09:01:28, the responder acted 16 seconds late.

Now change one fact. The second alert identifies another group with the same display name. Decide which part of the original finding survives. Explain why the current empty roster cannot settle that question. Then try the [decision questions](#decide).

Read [Microsoft’s global group audit guide](https://learn.microsoft.com/en-us/previous-versions/windows/it-pro/windows-10/security/threat-protection/auditing/audit-security-group-management) and [Wazuh’s distinction between archives and alerts](https://documentation.wazuh.com/4.14/user-manual/manager/event-logging.html). Bring that distinction to the missing-event case in the TEMPLATE study.
