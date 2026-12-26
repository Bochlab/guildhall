## Where would the evidence exist?

Operations asks whether a report from the collector can rule out a manifest edit. Start by predicting which computers would log a group change and a file operation. Each computer needs effective auditing for the relevant activity, and a collector needs an intact copy of the resulting events.

Allow five minutes. Draw two rows headed `winterfell` and `castelblack`.

### Audit generation has conditions

Windows Advanced Audit Policy breaks broad categories into subcategories. A domain Group Policy Object (GPO) expresses intended settings. A record of **effective policy** tells you what a computer was actually configured to audit at the time observed. Check the event source and time when comparing the two. A later policy snapshot alone cannot establish previous coverage.

| Activity | Where to look in this case | Conditions and evidence |
| --- | --- | --- |
| Successful addition to global ManifestEditors | `winterfell`, Windows Security log | Account Management → Audit Security Group Management, Success. Event 4728 records an addition. 4729 records a removal. This subcategory has no failure events. |
| Modification of the group's directory attribute | `winterfell`, Windows Security log | DS Access → Audit Directory Service Changes, Success. An appropriate system access control list (SACL) entry on the directory object must audit the write. In 5136, check the object, attribute, value and operation. |
| Creation of a logon session | The computer accepting the logon | Logon/Logoff → Audit Logon, Success. A 4624 records a successful logon. It gives session context for a later record on that same computer. |
| Use of an audited file access right | `castelblack`, Windows Security log | Object Access → Audit File System, Success, and a matching file SACL entry for the principal and right. In 4663, inspect the object, subject and access used. |

A SACL specifies which accesses to audit, including matching principals and rights. Permission entries determine what access is allowed. One can exist without the other. The 4728 audit comes from Security Group Management and has no per-group SACL prerequisite. For 5136, a `member` attribute with a **Value Added** operation can corroborate an addition if the object and value match. Events for other attributes or removed values answer other questions. The similarly named Audit Group Membership subcategory can record groups in a logon token as 4627 when Audit Logon is also enabled. It answers a session question, while 4728 records the directory change.

### Exhibit P · Policy and collection notes

The records custodian supplied these notes for February 3, 2026, in Coordinated Universal Time (UTC).

| Source | Effective settings collected at 10:40 UTC | Coverage note |
| --- | --- | --- |
| `winterfell` | Security Group Management and Logon, Success. Directory Service Changes, Success. No SACL entry audits writes to `member` on north ManifestEditors. | No interruption reported in the supplied controller collection interval of 10:40–11:00 UTC. |
| `castelblack` | Security Group Management, Logon and File System, Success. The sailing file's SACL audits successful `WriteData` for Everyone. | The custodian verified a gap in the supplied file server Security evidence from 10:48:30 UTC up to 10:54:00 UTC. Source records for that interval are unavailable in the packet. |
| Collector | Subscription selects the relevant Security events from both hosts. | Records can arrive late or be delivered more than once. The exported packet is a selection. |

Windows Event Forwarding (WEF) delivers selected events that the computer has already logged. A working subscription does not enable auditing. A missing forwarded event can reflect audit settings, the SACL, filtering, retention, delay or a gap in the evidence selection. The gap in this case does not establish its own cause.

For a worked example, a matching 4663 shows that an audited access right was used on the named object. On this file, `WriteData` is evidence of a write operation. The event does not include the bytes written or the resulting vehicle list. To establish what changed, compare file versions or dispatch reconciliation records.

In your two host rows, write the event you would seek for the membership addition and for a file write. For each, list one reason it might be missing. Then explain in one sentence why 4728 could be present on `winterfell` without a corroborating 5136 in this packet.

Further reading. Compare how the subcategories generate records, then follow the forwarding article's explanation of collection. [Advanced audit policy](https://learn.microsoft.com/en-us/windows-server/identity/ad-ds/plan/security-best-practices/advanced-audit-policy-configuration) · [Audit Directory Service Changes](https://learn.microsoft.com/en-us/previous-versions/windows/it-pro/windows-10/security/threat-protection/auditing/audit-directory-service-changes) · [Windows Event Forwarding](https://learn.microsoft.com/en-us/windows/security/operating-system-security/device-management/use-windows-event-forwarding-to-assist-in-intrusion-detection).
