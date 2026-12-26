## One company, two directories?

The ferry company buys a freight line. Its engineers promise that “everyone will be on the same network.” Before signing off, draw what would still have to be administered separately. Take five minutes with the records below. You need only the distinction between a controller and a file server.

A **domain** groups directory objects under a common name and account policy. Its controllers maintain a full copy of that domain’s directory partition, the part containing its accounts. A **tree** joins domains that share a continuous naming hierarchy. A **forest** contains one or more trees whose domains share the definitions of object types (the *schema*), configuration and a common administrative foundation. Whoever controls that foundation can affect the whole forest. Treat it as a security boundary when deciding whom to trust with administration.

## Read the chart from the root

Game of Active Directory (GOAD) provides the following names. North Quay, its staff, tickets and business records are fictional additions. Read the arrows as directory structure. They say nothing about which network connections a firewall permits.

```diagram
alt: In the Fleet forest, kingslanding serves the root domain sevenkingdoms.local. Winterfell serves its child domain north.sevenkingdoms.local. In the separate Freight forest, meereen serves the single domain essos.local.
Fleet forest -> sevenkingdoms.local (kingslanding): root
sevenkingdoms.local -> north (winterfell): child domain
Freight forest -> essos.local (meereen): root
```

The smaller name below each domain identifies its controller. In this chart, **north** abbreviates `north.sevenkingdoms.local`. The dots help you read the hierarchy, but a suffix alone cannot prove a forest relationship. A forest can have multiple trees with different names. Here we also have the lab inventory.

| Edition | Machines added | Question it can illustrate |
| --- | --- | --- |
| GOAD-Mini | kingslanding | What does one controller keep? |
| GOAD-Light | winterfell and castelblack | How does a member in a child domain use its controller? |
| Full GOAD | meereen and braavos | What crosses an independently administered forest boundary? |

A **member** is a computer joined to a domain. In the full case, `castelblack` serves files in north and `braavos` belongs to essos. No student needs a running network for these exhibits.

## Draw from memory

Cover the chart. Start at Mina’s desk in north. Name her domain, its controller and the server holding her file. Now add a freight employee in essos. Circle the boundary where a separate administration team must agree to a change. If you have circled every computer, label each one by job before trying again.

Compare your sketch with the [GOAD lab index](https://orange-cyberdefense.github.io/GOAD/) and [Microsoft’s logical model](https://learn.microsoft.com/en-us/windows-server/identity/ad-ds/plan/understanding-the-active-directory-logical-model). Keep it for [the locator exercise](#locator).
