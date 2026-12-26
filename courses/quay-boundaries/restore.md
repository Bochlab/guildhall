## Prove a directory recovery plan

Allow 55 minutes after deployment. You will use the **GOAD-Light** directory services Range. It has two controllers and one member server. A small, reversible rehearsal lets the directory owner distinguish retaining an identity from creating another object with a familiar name.

This lab uses the existing GOAD root domain, controller and administration tools. Use only kingslanding and the new TrainingReview OU. Leave the child domain untouched. The second forest from the earlier case is outside this Range. Do not use public lab credentials, attempt to gain access or change a supplied account.

## Verify the starting point

> [!NOTE]
> A desktop can be available before directory services respond. After a restart, repeat the read-only checks below until the domain answers. If the training objects already exist or a snapshot warning appears, request a fresh copy before you create anything.

This exercise requires WireGuard and a change reviewer. Before launch, obtain the private lab access notice and the name of your reviewer from the lab owner. If you are studying alone without that approval, use the case to predict the result and leave the Range pending. Wait for the deployed state. On your approved class computer, expand **Other ways in** if needed. Choose **WireGuard config** on the Range, import that file into the approved WireGuard client and activate just this tunnel. If the login notice or profile is unavailable, contact the instructor through the private class channel. Never submit the profile. Disconnect and remove it after the exercise. On the Range map, locate DC01. Connect by Remote Desktop to its displayed address with the instructor-provided isolated lab login. Use Windows PowerShell with the authorized directory administration context. If the session or domain differs from your assignment, stop.

```powershell
hostname
$root = (Get-ADDomain).DistinguishedName
$root
Get-ADOrganizationalUnit -Filter 'Name -eq "TrainingReview"'
```

Expect kingslanding, `DC=sevenkingdoms,DC=local` and no TrainingReview OU. Wait for the controller after startup. If the OU already exists before your first attempt, request a fresh copy. Keep the tunnel configuration and login out of your report.

## Make a bounded recovery record

1. In Active Directory Users and Computers, create an OU called TrainingReview directly under the domain. Protect it from accidental deletion. Inside it create a global security group called ReviewReaders and one **disabled** account with full name and account name review.hold. Do not grant the group any resource permission.
2. Put the disabled identity in ReviewReaders. Record the group, its scope and the member SID. Predict whether a group assignment alone allows a disabled person a new domain sign-in.
3. In the same PowerShell window, export the membership reference on this controller. This is evidence for rebuilding an assignment. It cannot restore the directory.

```powershell
Get-ADGroupMember ReviewReaders |
  Select-Object SamAccountName,@{n='MemberId';e={$_.SID.Value}} |
  Export-Csv C:\ReviewRoster.csv -NoTypeInformation
Import-Csv C:\ReviewRoster.csv
```

4. Remove only review.hold from the new group. Do not delete the user. Read the membership again and note the time. Confirm that your file still names the original principal.
5. Ask your designated reviewer to authorize the restoration. Draft your proposal in **Report**. For an assigned portfolio, copy the redacted proposal under **Membership recovery record** in **Campaign assessment** in Learn. Include the member, group, permitted window and stop condition. Keep your earlier sections and choose **Submit portfolio**. Wait for explicit approval in **Latest shared feedback** for this change and retain its timestamp in your next update. Without a portfolio, follow the lab owner’s change approval process. Stop if you have no authorization. Keep the written approval and time with your notes. Once approved, restore the recorded membership using the existing object. Confirm the same SID, a disabled identity and a single direct member. Use the Security log to compare global group removal and addition for these two objects. Record both times and the target and member fields. A missing audit record is a coverage issue. Preserve the gap and consult the instructor.

## Close the exercise

Submit and review any failed Check before repeating a step. If a tool is missing, stop and have staff verify the controller image. Do not install dependencies or change logging. Explain how you would test the service after a real recovery and name one item absent from a membership export.

For the optional Campaign grade, **Membership recovery Checks** contribute three points from the Range. Your **Membership recovery record** contributes three more. Add the dated approval, before and after states and two event references. Use stable labels in place of full identifiers. For the other half of the record, compare the preserved roster with a fresh membership read and check the disabled state separately. What still requires a service owner’s test?

Update your **Report**. If assigned, copy the redacted update into **Campaign assessment** and choose **Submit portfolio** again with earlier entries intact.

Leave the training OU intact for grading. Reset discards this exercise. Read the Debrief and destroy your individual Range after review.

[Microsoft security group documentation](https://learn.microsoft.com/en-us/windows-server/identity/ad-ds/manage/understand-security-groups)
