## Read the actor, group and member

An analyst sees `relief.temp` on a membership alert and writes that the relief clerk gave themself access. Find the field that could support that claim before it goes into the incident record.

Allow five minutes. Keep Exhibit W4 handy for the next two pages.

### Exhibit W4 · Source event excerpt

This excerpt lists named fields from the synthetic Windows event in a shorter form. Extensible Markup Language (XML) is the structured representation of the original Windows record. The source channel is the Security log. Event ID identifies the type of activity. Event Record ID is the record number assigned in the source log.

```text
System
  Provider         Microsoft-Windows-Security-Auditing
  EventID          4728
  Channel          Security
  Computer         winterfell.north.sevenkingdoms.local
  TimeCreated      2026-02-03T10:48:00Z
  EventRecordID    8244
EventData
  SubjectUserName   svc.quayops
  SubjectDomainName NORTH
  SubjectUserSid    S-1-5-21-1111111111-2222222222-3333333333-1401
  SubjectLogonId    0x2b14
  TargetUserName    ManifestEditors
  TargetDomainName  NORTH
  TargetSid         S-1-5-21-1111111111-2222222222-3333333333-2302
  MemberName        CN=relief.temp,OU=Dispatch,DC=north,DC=sevenkingdoms,DC=local
  MemberSid         S-1-5-21-1111111111-2222222222-3333333333-1512
```

A security identifier (SID) identifies a Windows security principal. The names help people read a case. The SIDs help compare the same group or account across records even if display names change. A distinguished name (DN) gives the member's directory location in the event. Its components include common name (`CN`), organizational unit (`OU`) and domain component (`DC`).

| Evidence in W4 | Interpretation |
| --- | --- |
| `Subject*` | The change ran under the recorded security context of `NORTH\svc.quayops`. The record alone cannot identify the human or automation behind the account. |
| `TargetUserName`, `TargetDomainName`, `TargetSid` | The **group** receiving the change, even though the field includes the word “User”. |
| `MemberName`, `MemberSid` | The member added to the group. |
| `SubjectLogonId` | A local session identifier you can compare to the **New Logon** ID, XML field `TargetLogonId`, in a 4624 on the same computer. Check account SID and time as well. |

### Find the distinguishing fields

4728 is an addition to a global security group. A 4732 is an addition to a security-enabled local group. That may be a machine-local group on a member server or a domain-local group on a domain controller. A 4756 is an addition to a universal security group. Use the event ID, source computer and target SID together. Event 4737 describes a global group change and is insufficient to identify a specific member addition.

For a worked example, suppose a second 4728 says `SubjectUserName=svc.quayops`, `TargetUserName=ManifestEditors` and `MemberName=CN=lead.park,OU=Dispatch,DC=north,DC=sevenkingdoms,DC=local`. The same account acted on the same named group, with a different member. Approval for one member cannot be transferred to the other. Use the full target and member SIDs where available.

Independently annotate W4 with **actor**, **target**, **member**, **event time** and **source reference**. Then finish this sentence with evidence. “I would correlate this change with a logon record on ___ by matching ___ to ___.” Add one question that neither record can answer on its own.

Further reading. Microsoft documents 4728 in the group management reference and uses the parallel 4732 record to describe the field layout. Use the 4624 reference to look up the New Logon fields. [Group change event IDs](https://learn.microsoft.com/en-us/previous-versions/windows/it-pro/windows-10/security/threat-protection/auditing/audit-security-group-management) · [Membership event fields](https://learn.microsoft.com/en-us/previous-versions/windows/it-pro/windows-10/security/threat-protection/auditing/event-4732) · [Logon event fields](https://learn.microsoft.com/en-us/windows/security/threat-protection/auditing/event-4624).
