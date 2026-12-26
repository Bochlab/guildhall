## Prove the change can be seen

The reviewer asks for an event that shows the unwanted editor membership was removed. The collector's search is empty. Where should you look before making any claim about the directory change?

### Separate generation from collection

Use Advanced Audit Policy Configuration on the computers that generate the events. A successful update to a domain global security group's membership is recorded in the Security log of the domain controller that processed the change when **Audit Security Group Management** success auditing is in effect. Account disablement belongs to **Audit User Account Management**. Access to the manifest is evidence from the file or application tier. For Windows file-system auditing, configure the appropriate audit subcategory and the file or folder's **system access control list** (SACL), which selects activity to audit. Scope it to the relevant objects and operations to keep volume manageable.

| Security event | What to read |
| --- | --- |
| 4728 | Global security group member added. Read Subject, Group and Member for the actor account, group and added identity. |
| 4729 | Global security group member removed. Read the same fields for the removal. |
| 4725 | User account disabled. Read Subject and Target Account for the actor and disabled identity. |

Match the **security identifier** (SID), a stable Windows identity identifier, when a name is missing, shown differently or reused. Record the source computer, log, event ID, event record ID and time with its time zone. Compare against the permitted actor, group, account and change window on the ticket. The Subject identifies the security context that performed the operation. Independent records are needed to attribute intent or prove a particular person was at the keyboard.

```diagram
alt: The processing controller generates the Security event. A subscription forwards it to a collector where a reviewer can match it to the approved ticket.
Processing controller -> Event collector: selected events
Event collector -> Reviewer: search result
Reviewer -> Change ticket: reconciliation
```

**Windows Event Forwarding** (WEF) can send selected records through a subscription to a **Windows Event Collector** (WEC). It relies on the source generating, retaining and making the events readable. Confirm effective audit policy at the source, expected sources and subscription filters at the collector, source and collector retention, time synchronization and delivery delay. Protect exported evidence and limit who can change audit policy or clear logs. Monitor source coverage and forwarding health. Keep original timestamps and place compared records on a common time basis.

### Follow the missing record

A fictional pilot report shows a 4729 in the processing controller's local Security log. The collector has events from a different controller only. State what the local event can prove once you reconcile the fields, and where you would look for the coverage gap. Explain why an empty earlier search cannot prove that a group membership stayed unchanged.

Further reading. [Advanced audit policy settings](https://learn.microsoft.com/en-us/windows-server/identity/ad-ds/plan/security-best-practices/advanced-audit-policy-configuration) and [Windows Event Forwarding](https://learn.microsoft.com/en-us/windows/security/operating-system-security/device-management/use-windows-event-forwarding-to-assist-in-intrusion-detection)
