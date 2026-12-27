## North Quay Ferries workstation reference

**GOAD-Mini with WS01** · Windows 10 workstation `casterlyrock` · Domain `sevenkingdoms.local` · Controller `kingslanding`

In Event Viewer, open **Applications and Services Logs → Microsoft → Windows → GroupPolicy → Operational** (`Microsoft-Windows-GroupPolicy/Operational`).

| Find | Use |
| --- | --- |
| Local name and domain join | `Get-CimInstance Win32_ComputerSystem \| Select-Object Name,Domain,PartOfDomain` |
| Computer policy summary | `gpresult /scope computer /r` |
| Effective Domain firewall profile setting | `Get-NetFirewallProfile -Name Domain -PolicyStore ActiveStore \| Select-Object Name,Enabled` |

## Record the pair

Copy these fields from **Details → XML View**. Keep the full UTC timestamp and include the braces on the ActivityID.

**Computer in XML** ____________________ · **Channel** ____________________

**Shared ActivityID** ____________________________________________

| Event | EventRecordID | TimeCreated/@SystemTime (UTC) |
| --- | --- | --- |
| 4000 · Computer boot policy starts | __________ | ____________________________ |
| 8000 · Computer boot policy completes successfully | __________ | ____________________________ |

- [ ] Both records come from the same workstation and channel. Their full ActivityIDs match.
- [ ] I checked the event messages and the 8000 timestamp follows the 4000 timestamp.
- [ ] If the pair is incomplete, I marked successful completion as unconfirmed.

## Record the current state

**Domain and join status** ____________________________________

**Computer policy object and result** ________________________ **UTC** ____________

**Domain profile enabled** ____________ **UTC** ____________

A completed run and an enabled profile can coexist. Ask for the source of the setting before giving one policy credit.
