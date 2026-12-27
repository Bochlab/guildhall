## Account for an unexpected key record

The evidence desk finds an account change while the certificate request is still pending. Allow five minutes. In Windows Hello for Business hybrid key trust, a registered public key is synchronized to the account's directory key credential attribute (`msDS-KeyCredentialLink`). A key credential record is a distinct binding from a certificate's explicit issuer-and-serial mapping. A legitimate provisioning or device replacement can account for a change. Compare the mechanism with the documented deployment model and collect only evidence identifiers needed for review.

### G. Directory evidence for account governance

| Record | Supplied evidence at the stated cutoff |
| --- | --- |
| G1 | At 13:52, a directory change event (5136) records a new key credential reference for Bo's account by the approved synchronization identity. Enrollment case H-9 names his replacement device and the same reference. |
| G2 | At 14:04, a 5136 from the North controller records a new key credential reference for Iona by a help-desk delegation identity. Its effective rights include this attribute. The replacement-device case references an expected different identity. The central feed has this individual event. The local export for related changes after 14:04 remains outstanding. |
| G3 | The approved key trust workflow gives the synchronization identity controlled write access. The help desk is approved to validate a service ticket and read limited status. The covered audit scope lists the attribute on the two accounts. |

A directory change event supports a recorded operation on an audited object. Business approval, device identity and present directory state require further records. Successful-change coverage depends on the directory audit policy and the system access control list (SACL), the rule that chooses which changes are audited. Forwarding, retention and time range determine what a central search can show.

Limit sensitive attribute writers to documented identity services and narrowly delegated recovery roles. Reconcile additions and removals to approved provisioning and retirement records, investigate unmatched values, and use an authorized targeted recovery plan that preserves valid enrollment (C17). Evidence of a suspect directory key binding and evidence of a questionable CA-signed badge go to distinct owners. Certificate revocation records address certificates and relying-party status. Directory key records require directory identity governance.

**Exercise G.** Explain why G1 and G2 deserve different follow-up. For G2, state what you can verify now, the current-state and authorization evidence still needed, and the expected results of approved enrollment, unauthorized modification, and device retirement. Include one reason to preserve the rest of a user's verified records. Then [review the identity decisions](#identity-check).

Read [Microsoft Learn on hybrid key trust](https://learn.microsoft.com/en-us/windows/security/identity-protection/hello-for-business/hello-hybrid-key-trust) and [Microsoft Learn on audited directory changes](https://learn.microsoft.com/en-us/windows/security/threat-protection/auditing/event-5136).
