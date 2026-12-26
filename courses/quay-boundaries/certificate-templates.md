## Approve a certificate for one purpose

The portal owner asks to renew a certificate used to identify the server to dispatch desks. Another team proposes adding client authentication “in case we need it later.” What evidence would you require before approving that wider purpose?

Allow five minutes. Treat the record below as a proposal and compare it with the stated service need.

## Check who defines the request and who accepts it

An AD CS **certificate template** is a reusable policy for a type of certificate. Enterprise CAs can use templates stored in the directory. A template can constrain who enrolls, where subject identity information comes from, allowed purposes, key handling, validity, and approval requirements. A template can exist in the directory before any particular CA is configured to issue it. Effective issuance depends on the CA's configuration, the template and its permissions, request eligibility, and any required approvals.

**Enhanced Key Usage** (EKU) lists intended uses, such as server authentication or client authentication. A service that relies on a certificate also has its own validation rules. Certificate-based account authentication includes an account-binding decision, and a successful authentication still leaves the resource to authorize the operation.

### Exhibit C2

| Review field | Portal TLS draft |
| --- | --- |
| Business use | Identify the portal to dispatch desks |
| Published for issuance | Quay Issuing CA |
| Enrollment | Approved portal server group |
| Identity in the certificate | From the approved portal's directory record |
| Purposes | Server Authentication and Client Authentication |
| Template changes | Restricted to the certificate policy group |

Compared with the approved use, Client Authentication adds an identity use the service owner has not justified. The reviewed design would limit the certificate to Server Authentication and preserve the narrow enrollment scope. The reviewer should also verify that renewal works before the first certificate expires, and that the application uses the renewed certificate with the expected name and chain. A narrowed template affects future issuance. Previously issued certificates need a separate inventory and a decision on replacement or revocation.

AD CS **administration** can change CA configuration. **Certificate management** handles issuance decisions and revocation according to policy. Template editing and publishing deserve their own review. Keep the people who define policy, approve an exceptional request, and verify the outcome accountable, and check whether they are actually independent.

Mark the field that expands the intended use. For independent review, take a second draft with Server Authentication only. It still publishes on the intended issuer but changes enrollment from the portal server group to all domain computers. The name still comes from the directory. Write a decision citing the changed permission, a narrower rule, and one expected acceptance and refusal in supplied issuance records.

Try [the certificate decisions](#pki-check). See [Microsoft Learn on templates](https://learn.microsoft.com/en-us/windows-server/identity/ad-cs/certificate-template-concepts) for template scope and [AD CS administration responsibilities](https://learn.microsoft.com/en-us/windows-server/identity/ad-cs/secure-delegate-audit-certification-authority) for review and auditing.
