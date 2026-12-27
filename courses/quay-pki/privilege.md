## Decide which authority follows the badge

The relief desk account may read a manifest after sign-in. Why might a fresh session show a different release decision? Allow six minutes. A certificate issuance policy describes the conditions or assurance under which the issuer granted it. An Object Identifier (OID) identifies the policy. Windows Authentication Mechanism Assurance can associate an issuance-policy OID with a universal security group for applicable Kerberos certificate sign-in. The resulting session can carry that group in its authorization context, independently of the account's standing group memberships in the directory.

### F. Authority and patch extracts

| Record | Supplied evidence at 14:25 |
| --- | --- |
| F1 | Relief Badge is published on Harbor. Its “Supervised Check” issuance policy is associated with Safety Release. The manifest policy uses Safety Release to authorize release approval. The approved business use for Relief Badge is read only. |
| F2 | The audit team's signed baseline expects Relief Badge to have Client Authentication alone in its application policy. Harbor's receipt for the applicable CVE-2024-49019 fix is an uncompleted change order. Standby's signed receipt confirms the supported build and applied fix, and names the post-restart version. Harbor's ordinary renewal trial only recorded a successful sign-in. |
| F3 | An earlier approved engineering badge carries a different issuance policy. The linked universal group is used only for an engineering attendance view. That group has read-only authority there. |
| F4 | A privileged control register requires independent sign-off for both certificate issuance policy changes and changes to linked groups or their resource permissions. Its owner is the joint directory and business authorization board. |

```diagram
alt: The issuer records an issuance policy in a certificate. A directory link translates that policy to a group in a qualifying session. The manifest service evaluates the resulting group for the requested action.
Issued policy -> Directory group link: assurance rule
Directory group link -> Session group: qualifying sign-in
Session group -> Manifest decision: permitted action
```

Evaluate issuance-policy links alongside enrollment eligibility and the actions each linked group authorizes (C13). Reconcile the approved business purpose with the certificate policy, directory link and fresh application access result. A directory membership roster omits the session evidence you need for that check.

For the separate application-policy patch concern CVE-2024-49019, confirm the relevant update on every applicable issuer, review older template versions and published enrollment permissions, and constrain subject and application policies to approved purposes (C15). Require an issued-certificate review from the approved pilot record and a supplied denial or constrained outcome for the excluded policy. A controller's sign-in success covers part of availability. The issuer's signed output carries the evidence about permitted application policies. [Microsoft Learn on the application-policy security control](https://learn.microsoft.com/en-us/defender-for-identity/security-posture-assessments/certificates#prevent-certificate-enrollment-with-arbitrary-application-policies-esc15) · [Microsoft Security Update Guide for CVE-2024-49019](https://msrc.microsoft.com/update-guide/vulnerability/CVE-2024-49019)

**Exercise F.** Mark one relationship to review in F1 and two independent evidence gaps in F2. Describe how an allowed reader session, a denied reader release action and a separate authorized releaser establish different parts of the acceptance decision. Decide what distinguishes F3 from F1. [Microsoft Learn on issuance-policy group links](https://learn.microsoft.com/en-us/windows/security/identity-protection/credential-guard/additional-mitigations)
