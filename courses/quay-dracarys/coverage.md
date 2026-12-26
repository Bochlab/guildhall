## Work out what should have arrived

A dashboard search finds no ledger write between 06:16 and 06:28. Can you use that result in a shift handoff? Allow five minutes and give your answer a time window.

A detective control is a check that makes a condition visible once it occurs. Its **coverage** depends on where the action is observed, which actions are recorded, which records reach the reviewer and how promptly they arrive. Windows Event Forwarding (WEF) forwards selected events. A subscription is the rule for what to forward from which senders. A heartbeat indicates contact from a sender for a subscription. Evidence about one subscription has that subscription’s scope.

Windows Security event **4769** on a domain controller records a Kerberos service ticket request. Read its result before describing issuance. **5145** reports a network share access check. A share-level success leaves the file system’s later decision and actual use of the access right open. Windows file event **4663** records use of an audited right. The relevant audit policy and the file’s system access control list (SACL), which says which accesses to audit, must cover the operation. The write event gives you the object and the security identity associated with the write. The business approval and the saved content need corroboration.

```diagram
alt: Audit scope determines whether activity creates a source record. The subscription selects records for forwarding. Delivery and the time window determine what reaches the analyst’s search.
Activity -> Source record: audit scope
Source record -> Subscription: event selection
Subscription -> Analyst search: delivery and time window
```

### A9 shows coverage at 06:28

| Path | Source settings | Visibility at the monitoring desk |
| --- | --- | --- |
| Balerion Security | Success 4769 in scope | Identity subscription reporting normally. A4 is present. |
| Vhagar Security | Detailed File Share for the read share. Successful WriteData under File System auditing for the R4‑218 ledger file, with a matching SACL recorded in the last policy inventory. | Share Access subscription delivered A5 late. Ledger Writes subscription, which selects 4663, last reported contact at 06:15. The desk flagged 06:16–06:28 for review under its local monitoring procedure. A current source export has been requested. |
| Syrax application | Service journal captures run outcomes | Abbreviated run receipt A6 is available. Richer local input receipt is available only through the application owner. |

### Limit the negative

Use a simpler case first. A delivery scan is missing at the warehouse desk while the scanner uploads are delayed. The result describes the desk’s view of the delivery window. A scanner export that spans the window can test whether a scan was recorded there.

Now state the strongest claim supported by A9 for the ledger write search. Identify the exact file and operation, local generation conditions, expected subscription and what makes its interval suspect. Explain what a healthy identity subscription contributes to that claim. Mark one point where the record might fail to reach you.

Further reading: [Microsoft’s guidance on Windows Event Forwarding](https://learn.microsoft.com/windows/security/threat-protection/use-windows-event-forwarding-to-assist-in-intrusion-detection), [event 4769](https://learn.microsoft.com/windows/security/threat-protection/auditing/event-4769), [event 5145](https://learn.microsoft.com/windows/security/threat-protection/auditing/event-5145), and [event 4663](https://learn.microsoft.com/previous-versions/windows/it-pro/windows-10/security/threat-protection/auditing/event-4663).
