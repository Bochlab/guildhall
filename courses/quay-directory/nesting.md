## From a duty to a permission

Dispatch has 36 clerks. Attaching each name to each sailing folder would turn a single job change into dozens of edits. Use five minutes to trace one reusable assignment. You need the difference between an OU and a security group.

A group’s **scope** restricts whom it can contain and where it can be used. A common design groups people by duty in their account domain and assigns a local resource permission through a second group. A group inside another group is a **nested** member.

```diagram
alt: Mina belongs to Dispatch, a global group. Dispatch belongs to ManifestReaders, a domain local group. ManifestReaders is granted Read on the manifest folder.
Mina -> Dispatch (global): member
Dispatch -> ManifestReaders (domain local): member
ManifestReaders -> Manifest folder: Read
```

| Scope | Use in this design | Constraint to remember |
| --- | --- | --- |
| Global | Collect dispatch staff | Accounts and other global groups from its own domain |
| Domain local | Receive the folder permission | Grants rights within its own domain and can include eligible groups from trusted domains |
| Universal | Combine roles across domains in a forest | Can include accounts and global or universal groups from the forest |

This is the intended arrangement. It says nothing yet about an older session, a different route to the folder or a second permission at the network share. Read along each arrow and stop if one record is missing.

## Trace two requests

The duty roster says Mina should read, never edit. All three arrows above are documented. Predict the *intended* results of a read and an edit. Ask for observations of each. Testing only an edit denial would also give a green result if nobody could open the file.

Independently, replace Mina with Jo, Dispatch with NightCrew and ManifestReaders with SailingView. Then change the last grant from Read to Modify. Which change alters your risk decision, and who should approve it? Keep the original and both redrawings for the next seminar.

Review the [scope and nesting rules](https://learn.microsoft.com/en-us/windows-server/identity/ad-ds/manage/understand-security-groups) if you find yourself granting a right to an OU.

## Directory map

The relief desk can now find winterfell by name, but contact still times out. Your supervisor wants a map and a short support note before assigning the call. Allow ten minutes. Use the [two forests](#chart) and the [changed ticket](#locator).

1. Draw the two forests as labeled text lines. Place the three domains and five machines. Name the record owner for Mina’s account and for the manifest. For example, “desk → requests the timetable from → timetable service” describes a request, without claiming that it worked.
2. Mark the last confirmed step. Predict what a second desk on the same network would report if the problem were confined to the first desk. Explain which finding would widen the investigation.
3. Close with one conclusion you cannot draw from the timeout. Keep the hypothetical second controller separate from the inventory.

Check your map against the exhibit and the last confirmed step. For independent study, continue to the Quiz.

Use **Report** to prepare the labeled map, prediction and limit. **If assigned a portfolio**, open your assigned Campaign in **Learn → Paths**. Find **Campaign assessment** below the last Course and choose **Open portfolio** if closed. In **Redacted portfolio**, add your selected text under **Directory map** and remove any private details. Choose **Submit portfolio** and confirm. Reopen the Campaign to check that your text is there. The map earns two points, the supported prediction two and the limit one. The Quiz has a separate score.
