## Let the partner recognize a clerk

Essos offers to share archived sailing schedules from `braavos`. North Quay wants only nominated schedulers to read. The proposal says “trust between the companies.” Which forest needs to trust the other, and which team still decides what a scheduler can open?

Allow five minutes. Follow the account and the resource separately. The exhibit is a proposed design for the classroom.

## Point from the resource owner to the account owner

Within the Seven Kingdoms forest, `sevenkingdoms.local` and its child `north.sevenkingdoms.local` have an automatic two-way, transitive trust. **Two-way** means either side can be the accepting side. **Transitive** means authentication can follow eligible trust paths. These domains share a forest, so a separate domain or organizational unit can give autonomy to an administrator while forest-wide service administrators retain authority. If groups require isolation from each other's directory service administrators, plan for separate forests and review the connections that could reduce that isolation.

A forest trust joins the forest roots. It can extend authentication across domains inside the two participating forests. A second trust to a third forest creates no automatic trust with that third forest. For one-way access, write out which forest contains the account and which contains the resource. “Incoming” and “outgoing” are relative to the side displaying the trust.

```diagram
alt: In the proposal, Essos accepts identities from the Seven Kingdoms forest. That forest includes the North child domain where the schedulers' accounts live.
Essos root -> Seven Kingdoms root: accepts identities from
Seven Kingdoms root -- North child: same forest
```

Read the first arrow as “Essos trusts Seven Kingdoms.” A scheduler's access request travels to the resource in Essos. The arrow labels the direction of trust.

### Exhibit T1

| Gate | Approved scope |
| --- | --- |
| Forest trust | Essos accepts identities from the Seven Kingdoms forest |
| Selective authentication | Crossing Schedulers may authenticate to `braavos` |
| Archive resource permissions | Crossing Schedulers may read the sailing archive |

**Selective authentication** requires an explicit *Allowed to Authenticate* grant for the approved principal on the resource's computer in this proposal. Forest-wide authentication would broaden the opportunity to authenticate. The archive owner still controls resource permissions in either case.

An approved Crossing Schedulers member with the expected session can authenticate to `braavos` and read the archive when all three gates are in place. As a guided variation, keep the first two rows and remove the third. What would succeed and what would be refused?

Now redraw the trust for a separate request in which a nominated Essos account would read a North-owned briefing copy. Label the accepting side, the host authentication gate, and the resource permission. Say why a change for that new request needs its own review.

See [Microsoft Learn on directory autonomy and isolation](https://learn.microsoft.com/en-us/windows-server/identity/ad-ds/plan/autonomy-vs.-isolation) and [Microsoft Press on the selective authentication grant](https://www.microsoftpressstore.com/articles/article.aspx?p=3222421&seqNum=3).
