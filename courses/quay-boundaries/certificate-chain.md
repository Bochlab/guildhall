## Can the desk trust the portal?

A new relief desk opens the trial portal and reports a certificate warning. The portal owner says the certificate is unexpired. Which other facts matter before the staff can rely on the portal's identity?

Allow five minutes. In this exhibit “the desk” is the client and the portal is the server.

## Follow the certificate to an anchor

A **public key infrastructure** (PKI) establishes who may issue certificates, how private keys are protected, and what clients need to validate a certificate. A **certification authority** (CA) signs a certificate that binds a public key to an asserted identity under its issuance rules. The portal keeps its private key and proves possession during a **Transport Layer Security** (TLS) connection. The client checks the service name, permitted purpose, validity dates, signatures and certificate chain to a locally trusted anchor. Revocation behavior also depends on the client's checking policy and available status information.

```diagram
alt: The portal certificate was signed by the issuing authority. The issuing authority's certificate leads to the root that the desk trusts.
Portal certificate -> Issuing CA: signed by
Issuing CA -> Root CA: chains to
```

The certificate at the left represents the service. The two certificates to its right establish its chain to the root. Root distribution matters because it decides where the client anchors its trust.

### Exhibit C1

The fictional design uses a standalone offline root and an online issuing CA integrated with AD DS. **Active Directory Certificate Services** (AD CS) is the Windows Server role supplying these CAs. The offline root signs issuing CA certificates and has its own protected key, backup and publication schedule. The enterprise issuing CA supplies ordinary service certificates using directory-based templates. This lets the owner keep the root out of routine service while still serving renewals.

A pilot laptop has the approved root and an unexpired, correctly named portal certificate but has no copy of the issuing CA certificate and cannot retrieve it. The validation report says it cannot build the chain. The owner checks whether the portal supplies the expected intermediate certificate. Installing a different root adds trust and would require its own approval.

A **certificate revocation list** (CRL) is a signed list of certificates the issuer has revoked before expiration. Clients may obtain status via a **CRL distribution point** (CDP). A fresh list needs to reach clients. Caches can delay the effect of a publication, and an unreachable or expired list can leave status unknown or cause rejection, depending on the client. Renewals, endpoint reachability, and protected recovery of issuer keys and records all need owners.

Trace the missing issuing certificate in the worked case. For a new case, assume the client builds the chain, the name, purpose, and dates match, and its stated policy requires fresh status. It can only retrieve an expired CRL for the issuing CA's end-entity certificates. Identify the next owner and one artifact that would establish whether the service is ready for this client.

Read [Microsoft's CA role guide](https://learn.microsoft.com/en-us/windows-server/identity/ad-cs/certification-authority-role) for offline roots and [the revocation guide](https://learn.microsoft.com/en-us/windows-server/identity/ad-cs/operate-certificate-revocation-crl-cdp) for publication and client checks.
