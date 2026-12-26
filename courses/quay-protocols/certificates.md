## Verify the account behind the certificate

Allow five minutes. The badge application has a server certificate for its encrypted directory connection. A separate pilot lets an operator use a certificate for Kerberos sign-in. The shift note says “certificate valid” about both. Which validator makes each decision?

For LDAPS the client checks the receiving server's certificate and name. A channel binding requirement addresses how the client's authentication attaches to that TLS connection. For Kerberos certificate-based sign-in, the KDC must find a strong mapping between the trusted sign-in certificate and the intended account. Microsoft documents options including a validated security identifier (SID) extension and approved explicit strong mappings such as issuer and serial number. A trusted chain and a matching display name alone do not establish a strong account mapping. The certificate authority (CA) owner signs off on issuance, while the directory owner signs off on mapping and the per-DC outcome.

```diagram
alt: A badge client validates the LDAP server certificate for transport. In a separate flow the KDC evaluates a user's sign-in certificate and maps it to the intended account.
Badge client -> LDAP server: verify service identity
Sign-in certificate -> KDC -> Intended account: verify mapping
```

Read the result at the validator for each flow. A successful TLS badge read cannot clear a KDC certificate sign-in gate. A successful north-domain certificate sign-in on Winterfell covers that controller and mapping. The separate root-domain cohort needs its own evidence from Kingslanding.

## Use the update history as a conditional

Microsoft's KB5014754 moved applicable updated DCs to strong certificate mapping enforcement with the February 2025 updates, subject to rollout settings then in effect. Compatibility mode support ended with the September 9, 2025 security update. An image label or download date provides insufficient evidence of installed updates. In the fixture, ask for the post-restart servicing receipt and independently recorded strong-map success and weak-only-map refusal on each participating DC. Kdcsvc System events can help distinguish missing or mismatched mapping from other reasons a credential failed. When a renewed certificate no longer maps to the correct account, route the record to the issuing and directory owners to correct issuance or use an approved strong mapping. Preserve the required enforcement. [Microsoft KB5014754 and KDC event guidance](https://support.microsoft.com/en-us/servicing/os/windows-server/2022/05/kb5014754-certificate-based-authentication-changes-on-windows-domain-controllers)

Write a two-row gate for A10. Name a positive and negative result for Winterfell, then the same for Kingslanding. Underline the evidence the two rows need independently. Move to [the second window](#read-returns) when you have recorded your predictions in **Notes**.
