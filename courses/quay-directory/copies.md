## Two truthful answers

A second controller is proposed for the night terminal. The operations manager expects that the moment a person changes groups, every controller and every open application will agree. Allow five minutes to test that promise. Reuse the distinction between a site and a domain.

**Replication** moves directory changes among controllers. Many changes can be accepted by any writable controller for the relevant domain. Replication partners exchange updates, with schedules and network conditions affecting when another copy sees a change. Some operations have designated role holders. A second controller also needs a tested recovery plan, because a harmful change can replicate just as successfully as a good one.

## A hypothetical extension

GOAD has only one controller per domain in the chart. For this example alone, add North B to winterfell’s domain. Both are writable. The global catalog is a directory search service that can hold selected attributes of objects in other domains. Finding a user through it does not make a controller a writable copy of that user’s domain.

| Time, UTC | Record | Observation |
| --- | --- | --- |
| 05:50 | winterfell | New Dispatch membership saved |
| 05:51 | North B | Membership absent |
| 05:53 | North B | Same membership present |
| 05:54 | Desk session opened at 05:40 | File still refused |

North B lacked the saved membership at 05:51 and showed it by 05:53. Only North B was read again. To show that both still agree, compare the same attribute on both controllers at the same time. We cannot infer the precise arrival time. We also cannot infer that the already-open desk session has refreshed the identity information it uses.

```diagram
alt: Winterfell saves the membership at 05:50 UTC. North B shows it by 05:53. A session opened at 05:40 still receives a refusal at 05:54. Seeing the directory update does not establish that the session refreshed.
Write (05:50) -> Copy observed (05:53): directory update
Session (05:40) -> Request refused (05:54): existing context
```

## Decide what to compare

On the original GOAD chart an operator compares winterfell with kingslanding and calls the difference a replication fault. Underline each controller’s domain. Which assumption behind the comparison has failed? Specify the object, attribute, domain and observation times you would want in a valid comparison.

Keep the desk session separate in your notes. In the next Course you will test how old identity information can persist. Read [Active Directory replication concepts](https://learn.microsoft.com/en-us/windows-server/identity/ad-ds/get-started/replication/active-directory-replication-concepts).
