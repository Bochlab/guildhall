## Trust review at a glance

| Question | What to check |
| --- | --- |
| Which computer is this? | `[Environment]::MachineName` |
| Which domain and forest does DC01 report? | `Get-ADDomain -Current LocalComputer -Server kingslanding` |
| What is the one approved trust record? | `Get-ADTrust -Identity essos.local -Server kingslanding -Properties ObjectGUID` |
| Where does the evidence go? | `C:\TrustReview.csv` |

Run the full blocks in [the practical](#verify-trust) to write the evidence row. Use these lookups only on the approved DC01 desktop.

## Words for the handoff

| Term | Meaning |
| --- | --- |
| Parent-child trust | A two-way, transitive trust within one forest |
| Forest trust | A configured trust between the roots of two forests |
| External trust | A nontransitive trust between specific domains in different forests |
| Bidirectional | Either side can accept an identity from the other under the applicable authentication rules |
| Authorization | The resource's decision to permit an action |
| Object GUID | A unique identifier for a directory object, useful when two records have the same name |

## Before you submit

- [ ] The Workstation is `kingslanding` and the local domain and forest are `sevenkingdoms.local`.
- [ ] One evidence row contains the domain and trust object references from this Range.
- [ ] The named trust is `essos.local` and I compared its observed direction and forest transitivity with the ticket.
- [ ] My handoff reports a local configuration finding. Partner state, sign-in success, and resource permission remain open questions.

## Go further

Compare the local computer and signed-in user options in Microsoft's [Get-ADDomain reference](https://learn.microsoft.com/en-us/powershell/module/activedirectory/get-addomain?view=windowsserver2025-ps). Read how [Get-ADTrust](https://learn.microsoft.com/en-us/powershell/module/activedirectory/get-adtrust?view=windowsserver2025-ps) selects an object by identity. Return to [the ticket](#read-the-ticket) and explain which parts of your handoff would change if the signed-in administrator belonged to a different domain.
