## What did winterfell actually issue?

A colleague sees “service ticket issued” and tells dispatch to board. Before you accept that advice, trace what happens between the issuing controller and the file. A ticket for the file service and authorization to read the 06:10 manifest answer different questions.

In the same-domain example below, the desk discovers the controller through the Domain Name System (DNS). The **Key Distribution Center** (KDC) on `winterfell` uses the Active Directory Domain Services (AD DS) account database. The desk and servers rely on consistent names and synchronized clocks. Correct wall-clock time matters because the parties check ticket lifetimes and the freshness of proofs.

## Follow one normal Kerberos exchange

### Authentication Service (AS)

In this password-based example, the desk sends `AS-REQ` with pre-authentication data, typically a timestamp protected with a key derived from the user’s password. The KDC verifies the proof. A client may first receive a response asking it to supply pre-authentication and then retry. In `AS-REP`, the KDC returns a **ticket-granting ticket** (TGT), protected with the domain’s ticket-granting account key (`krbtgt`), plus a client copy of the client–KDC session key in a reply portion protected for the client. The desk can use that session key and present the opaque TGT in later requests. Mina’s password stays off the network in this exchange.

### Ticket-Granting Service (TGS)

On the first connection to this file service, the desk sends `TGS-REQ` to the KDC with the TGT, the requested service principal name (SPN) and an **authenticator**. The authenticator is a fresh proof, including a timestamp, protected with the client–KDC session key. The KDC validates the ticket and proof, resolves the SPN and, on success, sends `TGS-REP`. Its service ticket is protected with the target service account’s key. The client receives its own copy of the client–service session key in the protected reply portion, while the server can recover that key from the ticket.

### Application exchange (AP)

The desk sends `AP-REQ` to `castelblack` inside Server Message Block (SMB), the Windows file-sharing protocol. It presents the service ticket and a new authenticator protected with the client–service session key. The server opens the ticket and validates the proof. When the client requests mutual authentication, `AP-REP` returns proof protected with that same session key, confirming the server’s identity to the client. The server can then evaluate the authenticated client’s file request.

## Who can answer next?

Read from top to bottom for a first connection with mutual authentication. Each numbered box marks a point in time. The four desk boxes represent the same client before its first request and after each reply.

```diagram
alt: The desk requests a TGT from winterfell, then asks winterfell for a file service ticket. It presents that ticket to castelblack and receives a mutual authentication reply. A file read still needs its own result.
1 Desk -> 2 winterfell (Authentication Service): AS-REQ
2 winterfell -> 3 Desk (Holds TGT): AS-REP
3 Desk -> 4 winterfell (Ticket-Granting Service): TGS-REQ
4 winterfell -> 5 Desk (Holds service ticket): TGS-REP
5 Desk -> 6 castelblack (File service): AP-REQ
6 castelblack -> 7 Desk (Server identity confirmed): AP-REP
```

Cover the diagram below step 5. Which machine has yet to answer? The desk has heard from winterfell twice. The next request goes to castelblack, which must evaluate the ticket and authenticator itself.

## Stop at the last proven step

In a worked trace, Noor receives `AS-REP`, then `TGS-REP` for the file service. The server accepts `AP-REQ` and sends `AP-REP`. Only the later SMB response shows whether Noor can read a named file. Tickets can be cached, so a connection can have an application exchange without another visible trip to the controller.

Suppose a separate trace shows a `TGS-REP` but ends there. In one sentence say what it proves, then name the evidence needed to establish that the server accepted the caller and that the file opened. [Retest the trace](#ticket-check).

Compare the recipients and the proofs in Microsoft’s protocol synopsis. [Kerberos message synopsis](https://learn.microsoft.com/en-us/openspecs/windows_protocols/ms-kile/b4af186e-b2ff-43f9-b18e-eedb366abf13)
