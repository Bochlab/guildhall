## Check what the source defines

The coordinator calls TEMPLATE “the small ferry lab.” Before using a source to support approval, check what it defines. Allow five minutes.

TEMPLATE is an authoring scaffold in DreadGOAD, pinned here to `b67716870bc69a1bc86f29f4afbcf6ff40d278dc`. The loader deliberately omits TEMPLATE from its selectable environments. The data file records authoring intent. It has no observation of either booking. [Pinned TEMPLATE data file](https://github.com/Dreadnode/DreadGOAD/blob/b67716870bc69a1bc86f29f4afbcf6ff40d278dc/ad/TEMPLATE/data/config.json), [pinned lab loader](https://github.com/Dreadnode/DreadGOAD/blob/b67716870bc69a1bc86f29f4afbcf6ff40d278dc/goad/labs.py#L9-L17).

### Exhibit S · Source and local assumptions

| Layer | Item | Claim supported |
| --- | --- | --- |
| Scaffold | `template.lab` | One declared domain for the two hosts below |
| Scaffold | `dc01` → `dctemplate` | Controller slot and host name for `template.lab` |
| Scaffold | `srv01` → `srvtemplate` | Member server slot and host name for `template.lab` |
| North Quay overlay | Practice directory and practice file service | In the case, the controller slot handles identity and the member slot serves the synthetic documents. |
| North Quay overlay | Secure room, booking records, fixture and access policy | Local author decisions supported by the case exhibits. |

```diagram
alt: TEMPLATE declares the controller host dctemplate and the member host srvtemplate in template.lab. The exhibit describes domain roles.
TEMPLATE -> template.lab: declared domain
template.lab -> dctemplate: controller slot
template.lab -> srvtemplate: member slot
```

The lines record domain membership and roles. They say nothing about allowed network traffic. The ferry roles, file policy and test results belong to the overlay.

### Route a disputed claim

The source can support the claim that the two intended host names share a domain. If someone claims that a particular manifest exists on the member server, ask for the fixture record or a supplied observation of that document. In your ledger, assign sources to two further claims.

1. The member server and controller share a declared domain.
2. A learner session stayed inside the authorized boundary.

For each claim, write what evidence would change your conclusion. If you find yourself citing a diagram arrow as evidence of containment, ask what that arrow labels. Then [check a source claim](#scope-practice).

Further reading on the difference between a domain and the machines that serve it. [Microsoft Learn on the AD DS logical model](https://learn.microsoft.com/en-us/windows-server/identity/ad-ds/plan/understanding-the-active-directory-logical-model).
