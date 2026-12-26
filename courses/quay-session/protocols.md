## The notice board still loads

An arrival-board application reads staff names from the directory. It still displays the roster after its Kerberos configuration moves out of sync. Its owner reports success. What evidence would show how it authenticated and whether the directory traffic was protected?

## Name the application protocol and the proof

**NT LAN Manager** (NTLM) is Windows’ legacy family of challenge-response protocols. In an ordinary remote exchange the client begins negotiation. The server sends a challenge. The client computes a response using credential-derived information, without transmitting the password itself. For a domain account the server can ask a domain controller to validate the response. For a local account the relevant account store is on the server. NTLM can provide negotiated session protection, but its ordinary exchange lacks Kerberos-style proof of the service’s identity.

Windows’ **Negotiate** security package can choose Kerberos or NTLM. Application behavior, available identities and policy affect that choice. A service that succeeds with NTLM may still have a Kerberos naming problem. For approved migration work, audit where NTLM is actually used, identify the dependency, and test the supported replacement before restricting it.

**Lightweight Directory Access Protocol** (LDAP) lets applications read or modify directory entries within their rights. A **bind** establishes a client’s authentication context for directory operations. A simple bind typically supplies a name and password. It needs a protected transport. A **Simple Authentication and Security Layer** (SASL) bind can use a mechanism such as Kerberos. The bind record and transport record answer different questions.

| Evidence | Protection it shows | What to verify |
| --- | --- | --- |
| Signed SASL LDAP | Message integrity | For confidentiality, confirm SASL sealing or TLS |
| LDAP over Transport Layer Security (TLS) | Encryption and integrity in transit | Validate the server certificate and name |
| Valid channel binding on an applicable TLS and SASL bind | Authentication is tied to that TLS channel | Check support and enforcement for that bind type |

TLS can start when the client connects (LDAP over TLS, often called LDAPS), or when it upgrades the connection with StartTLS before binding. LDAP signing protects against modification. SASL sealing or TLS protects content from observation in transit. A TLS connection alone gives no evidence that channel binding was supplied or enforced. A simple bind over TLS does not use the SASL channel-binding check described here.

## Review two connection records

The board’s supplied record says “TLS, trusted server certificate, SASL with NTLM, channel binding verified.” The transport is protected and the bind is tied to it. The record still identifies an NTLM dependency to investigate.

For a different app, the supplied record says “SASL with Kerberos, signed, no TLS, sealing disabled.” Decide whether the messages have integrity and confidentiality. Name one compatible protection that would address the gap. An “LDAP connected” status alone is too broad to support the decision. [Assess the two clients](#protection-check).

Use Microsoft’s matrix to check which protections apply to each bind type. [LDAP signing and protection layers](https://learn.microsoft.com/en-us/windows-server/identity/ad-ds/ldap-signing), [LDAP channel binding](https://learn.microsoft.com/en-us/windows-server/identity/ad-ds/ldap-channel-binding), [NTLM protocol overview](https://learn.microsoft.com/en-us/openspecs/windows_protocols/ms-nlmp/c50a85f0-5940-42d8-9e82-ed206902e919)
