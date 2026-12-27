## Decide who may change the issuer

A separate assurance team can approve a badge ticket only if it can rely on issuer policy and the integrity of CA signing and trust. Allow five minutes. Treat the CA signing key, its recovery copies, and the directory objects that publish root and authentication-issuer trust as privileged assets. Trust stores define which authorities verifiers rely on. An issuer can be approved for one use while a particular authentication trust store has narrower admission rules.

### C. Privileged access and custody extracts

| Record | Evidence at the stated cutoff |
| --- | --- |
| C-A | Harbor CA effective roles at 14:20 give Terminal Support both CA configuration management and certificate disposition. The approved role sheet assigns these functions to separate teams. |
| C-B | The offline recovery inventory lists one encrypted signing-key recovery copy with named custodians. Its quarterly custody attestation is unsigned. The latest hardware security module attestation is current. |
| C-C | The forest authentication issuer trust list matches its 08:00 approved contents. Effective permissions at 14:20 show a routine directory support group can change that list. |
| C-D | The issuer's source 4882 event reports a CA permissions change at 14:06. The local export carries the CA identity and change time. The compliance extract naming the approved grant holder is still due. |

A hardware security module (HSM) protects keys and supports controlled signing. The HSM attestation covers the device and its declared controls. Recovery copy custody takes separate evidence. Audit changes to issuer trust and other forest PKI publication objects as well as the issuer itself. Restrict trust and signing-key management to named custodians, protect encrypted recovery copies and require independently witnessed restoration readiness (C05). An unexpected permission deserves prompt correction and review of its effective period. Evidence of actual loss of key control warrants issuer-level incident response.

CA administrators manage settings. Certificate managers decide request disposition within assigned scope. Auditors need read access to evidence. Maintain separate named roles, constrain dispositions to authorized populations, and test overlapping role membership and separation behavior in a pilot before rollout (C07). Compare effective rights across local roles, directory groups and inherited rights. Check approval and audit coverage for each sensitive object (C18).

**Exercise C.** Your colleague would close C-C because its values match the baseline. Write a brief review that distinguishes state from change authority. For C-A and C-B, name one owner and one acceptable control result plus a contrasting failure result. State the evidence that would move your decision from a scoped issuance hold to an issuer-wide trust response.

Continue with [enrollment channel evidence](#channels). Read [Microsoft Learn on PKI design and signing-key protection](https://learn.microsoft.com/en-us/windows-server/identity/ad-cs/pki-design-considerations) and [Microsoft Learn on health and forest PKI publication data](https://learn.microsoft.com/en-us/windows-server/identity/ad-cs/monitor-ad-cs-health-enterprise-pki).
