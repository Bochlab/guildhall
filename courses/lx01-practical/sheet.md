## lx01 · Field guide

For each row, record the **source, subject, time and limit**. Use one assigned host and one named identity.

| Observation | Supported finding | Open question |
| --- | --- | --- |
| DNS A record | Address returned for the full name | Which machine answered there? |
| AD computer ObjectGUID | Identifier of the current directory object | Did the member authenticate recently? |
| Linux `adcli testjoin` success | The machine authenticated at test time | Does the relationship still work now? |
| Linux `id -u` | A numeric UID was returned on that host | Was it cached? |
| AD user SID | Windows identity of the selected account | Was a service session allowed? |

## Check a handoff

1. Compare the full computer name and address with the enrollment record. Preserve the current computer identifier.
2. Match the account and domain. Keep the UID, SID and observation time under distinct headings.
3. A machine timeout is inconclusive. An unexpected object identifier requires the change history. A host that resolves an identity may still refuse that person a session.

**Example.** A lookup succeeded and a visitor’s new session was refused. Both results can meet a rule allowing identity lookup while restricting sign-in. Ask for a service-specific decision before authorizing a session.

[Ubuntu AD client](https://documentation.ubuntu.com/server/how-to/sssd/with-active-directory/) · [Computer properties](https://learn.microsoft.com/en-us/powershell/module/activedirectory/get-adcomputer) · [User properties](https://learn.microsoft.com/en-us/powershell/module/activedirectory/get-aduser)
