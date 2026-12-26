## Decide which policy reached the kiosk

An approved kiosk policy says to turn off cached domain sign-in. A technician finds the policy in the directory and wants to close the case. What would establish that the setting reached the kiosk?

A Group Policy Object (GPO) holds managed Windows settings. Administrators link GPOs to directory locations such as an organizational unit (OU), a container used to organize accounts and computers. The setting for how many previous domain logons Windows can cache is a computer setting. For this decision, follow the workstation's computer object to the OU and check the policy result for that computer.

```diagram
alt: Follow the workstation computer object to its organizational unit and inspect the policy linked there. Check the workstation's computer-scope policy result to see which setting took effect.
Workstation object -> Organizational unit: current location
Organizational unit -> Linked policy: intended scope
Linked policy -> Computer policy result: verify applied setting
```

Windows normally processes local policy, then site, domain and OU policies. A policy that actually applies can supersede an earlier setting. Filtering, enforcement and inheritance can change the outcome. Scope is a prediction. Resultant Set of Policy (RSoP) reports the settings that took effect for the specified user or computer when policy was processed. Read its target, scope, timestamp and source policy. A current directory entry and an older report can both be accurate for their own times. [Microsoft Learn on Group Policy processing](https://learn.microsoft.com/en-us/windows-server/identity/ad-ds/manage/group-policy/group-policy-processing) and [Microsoft Learn on policy-result reporting](https://learn.microsoft.com/en-us/windows-server/administration/windows-commands/gpresult)

## Read the value and its owner

The default and the approved value might differ. A value of zero disables cached domain sign-in. A value of two permits locally cached sign-in information for up to two password-based domain accounts on that workstation. It says nothing about how many tries a person gets, how many days they can sign in, or which people currently have an eligible entry. [Microsoft Learn on the cached interactive logon setting](https://learn.microsoft.com/en-us/previous-versions/windows/it-pro/windows-10/security/threat-protection/security-policy-settings/interactive-logon-number-of-previous-logons-to-cache-in-case-domain-controller-is-not-available)

North Quay requires zero on shared ticket kiosks. These terminals handle current ticket work, which depends on the live service. The staffed window maintains continuity when the kiosk loses that dependency. Staff office desks have a different duty and may retain limited offline sign-in for local work.

## Check a practice record

On Tuesday an inventory shows the Label Counter computer object in the Label Stations OU. A confirmed computer-scope report from that same device shows a value of zero under Label Station Controls. A user report headed “Office User Settings” lists a printer preference. The computer-scope report answers the cache question. The other report answers a question about a user's printing environment.

Now imagine the same policy-result report was captured before the computer moved into Label Stations. State what you can say about the old value, what current evidence you would request, and who owns that request. Then [check the effective policy](#policy-check).
