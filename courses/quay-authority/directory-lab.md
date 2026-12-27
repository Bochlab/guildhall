## Decide what the grant covers

Allow 20 minutes after launch. Identity asks whether Roster Clerks and Relief Volunteers have the same roster authority on **ManifestEditors**. Compare two entries for that one group. Save a short evidence note on the assigned member server. This practice is optional and does not affect your grade.

### Read the supplied snapshot

**Supplied classroom evidence · D4-ACL-01 · 06:21 UTC in the case.** This follow-up excerpt expands D4 in the [case file](#case). Both grants and the group below belong to the fictional case. Use the exhibit as your source for this object's permissions.

Target group `CN=ManifestEditors,OU=Dispatch Groups,DC=north,DC=sevenkingdoms,DC=local`. This distinguished name identifies one directory object and its location.

| Principal | Effect | Right on this group | Inherited | Source in the exhibit |
| --- | --- | --- | --- | --- |
| Roster Clerks | Allow | Write Property on `member` | No | Entry on ManifestEditors |
| Relief Volunteers | Allow | Validated Self-Membership | Yes | Dispatch Groups OU grant scoped to descendant group objects |

The discretionary access control list (DACL) contains entries that govern access. An explicit entry is set on the object. An inherited entry comes from an ancestor such as an organizational unit (OU). The flag shows inheritance. The source column supplies the particular parent in this excerpt.

The group's `member` property is its roster. A write to that property can cover other members. A validated Self-Membership write covers adding or removing the caller's own membership under the validation rules. The excerpt supplies two grants. Effective access for a person also depends on their applicable group memberships and permissions, including other entries and ownership. A completed change needs its own observation.

### Verify the local collection point

If it is not already deploying, launch **GOAD-Light** from this Unit and open the **SRV02** Workstation in the browser. Sign in with the Workstation login shown by Guildhall and open Windows PowerShell normally. A local console login is enough for this exercise. Keep your sign-in details private.

```powershell
Get-CimInstance -ClassName Win32_ComputerSystem |
  Select-Object Name, Domain, PartOfDomain, DomainRole
```

Expect `castelblack`, `north.sevenkingdoms.local`, `True` and role `3` (member server). This is a live read of Windows' local join record. A domain join record can still be present when a controller cannot be reached. A current ManifestEditors roster would require a separate directory record.

If the desktop, login or local read is unavailable, or the values differ, pause and tell staff the Unit name and which step stopped. Work from the exhibit while you wait. Use only the supplied snapshot for directory evidence. Leave directory objects, accounts, permissions and protections alone.

### Save and submit the evidence note

Use your observed values for **Member**. For **Evidence**, copy the snapshot reference and choose a code for each remaining field.

| Field suffix or name | Allowed codes |
| --- | --- |
| `Origin` | `explicit` for an entry on the object or `inherited` for an entry received from an ancestor |
| `Scope` | `roster` for the member-property write or `self-only` for the validated write for one's own membership |
| `Finding` | `recorded-grants` for entries in a snapshot, `effective-access` for a resolved caller decision or `observed-change` for an attributable change receipt |

Replace the empty strings in this block, leaving the quotes in place. Run it on SRV02. On retry, replace only the note you created. Keep the note inside the assigned Range.

```powershell
$note = @'
{
  "Member": {
    "Host": "",
    "Domain": "",
    "Role": ""
  },
  "Evidence": {
    "Snapshot": "",
    "ClerkOrigin": "",
    "ClerkScope": "",
    "VolunteerOrigin": "",
    "VolunteerScope": "",
    "Finding": ""
  }
}
'@
$path = 'C:\Users\Public\Documents\QuayAuthorityDirectory.json'
Set-Content -LiteralPath $path -Value $note -Encoding UTF8
Get-Content -LiteralPath $path -Raw | ConvertFrom-Json
```

Check that the saved values agree with your two sources. Choose **Submit** and use the Check feedback to review your note. Before opening the Debrief, predict what further evidence Identity would need to decide whether a particular clerk can change someone else's membership. Keep this a proposed evidence request.

If your Workstation is unavailable, compare the two entries above and explain the evidence you would ask Identity to supply. Leave the live Member section and Submit for a working seat. Return to the [handover](#desk) to continue the Course.
