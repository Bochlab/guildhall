## Read the members behind the name

A collection named Test Desks contains a production ramp desk in yesterday's export. Today its owner has added an exclusion rule. What should you see before you sign the rollout ticket?

Allow five minutes. A **device collection** groups device records. A limiting collection caps the possible membership. Direct rules name device records. Queries select records that match criteria, and include rules take members of another collection. An exclude rule takes members away. If an include rule and an exclude rule both match a device, the exclusion wins. The site evaluates rules and stores the resulting collection membership. Changes in source data and rule evaluation can leave a snapshot behind the intended membership.

```diagram
alt: The limiting collection caps the candidates from selection rules. Exclusions remove devices from that capped set to produce evaluated members.
Candidate rules -> Limited candidates: within limit
Limiting collection -> Limited candidates: membership cap
Limited candidates -> Evaluated members: remove exclusions
```

For a prediction, intersect the candidate set with the limiting collection, then subtract excluded members. Compare the prediction with an actual evaluated export or obtain current evidence before signing. If a necessary exclusion is awaiting its own evaluation, the target export may still carry the unwanted device.

### Follow the ramp desk

The limit contains TEST-1, RAMP-1 and RELIEF-1. The candidate query returns TEST-1, RAMP-1 and OFFICE-7, and the hold collection contains RAMP-1. After evaluation with those inputs, the target contains TEST-1. OFFICE-7 falls outside the limit. RAMP-1 falls inside the limit and matches the exclusion.

Now add RELIEF-1 by direct rule while it remains inside the limit. Write the expected result and say which record you need after the rule is saved. A precise target record includes the collection ID, its evaluation time and the members. A deployment count alone hides a one-for-one substitution.

A limiting collection constrains membership. Read each device's other collection memberships separately when assessing its eligible maintenance windows. Continue to [the North Quay request and collection exhibits](#packet).

Further reading [Microsoft's guide to collection rules](https://learn.microsoft.com/en-us/intune/configmgr/core/clients/manage/collections/create-collections).
