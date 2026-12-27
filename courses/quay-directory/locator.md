## A working website, a missing controller

The public timetable loads on the relief desk. Domain services are unavailable. Both statements can be true. In five minutes, use the domain chart to decide which of two name lookups matters.

The **Domain Name System** (DNS) answers more than “what address goes with this name?” A service location record, written **SRV**, advertises a service, a host and a port. On a normal DNS-based lookup, Windows asks for candidate controllers and checks which can serve the client. An Active Directory **site** groups well-connected networks. Once the client knows its site it can prefer a closer controller. A site can include computers from several domains.

```diagram
alt: A DNS answer names a candidate controller. The desk still has to contact that candidate and confirm that it can serve the domain.
Desk -> DNS: request service
DNS -> Candidate name: SRV answer
Candidate name -> Controller check: contact host
```

## A dispatch ticket

The following summaries come from a fictional service desk. The two observations were made on the same desk within a minute. An address record supplies an address for a host.

```text
05:42  public timetable    address record   returned
05:43  north controllers   SRV record       no answer
05:43  DNS settings        public resolver only
```

The desk is asking a public resolver about internal names. Ask the network team to compare the desk with a known working desk on the same network and confirm the approved internal resolver. A missing answer might also mean a timeout, missing record or incorrect domain. Obtain the exact result before requesting a configuration change.

## Change one fact

Now the resolver returns winterfell. The contact check times out. Would changing Mina’s password repair that contact? Mark the last confirmed step on the diagram. Give the desk one next observation that separates a host problem from a problem confined to this workstation.

> [!NOTE]
> A valid SRV answer can be stale. It shows what was advertised when the answer was prepared.

Read the [DC Locator description](https://learn.microsoft.com/en-us/windows-server/identity/ad-ds/manage/dc-locator). The older discovery mechanisms differ by Windows release. This exercise follows the DNS path.
