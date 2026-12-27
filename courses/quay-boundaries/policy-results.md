## The model says five minutes

An administrator models tomorrow's relief shift and predicts the screen will lock after five minutes. A report from the desk says ten. The supervisor has a passenger briefing in twenty minutes. Which evidence would justify calling the configuration ready?

Allow five minutes. Keep the user, computer, setting, and observation time together while you compare the records.

## Read the links before the result

A link marked **Enforced** can preserve a higher-level setting against lower-level conflicts. **Block Inheritance**, set on a domain or organizational unit, blocks ordinary links from higher containers. Enforced links survive the block. A policy must still be eligible for the target. A filter can exclude a target even when a link is enforced.

Group Policy Modeling simulates how policy should apply under stated inputs. It leaves out local Group Policy. Group Policy Results retrieves the **Resultant Set of Policy** (RSoP) from the destination for the relevant computer and user. A report gives evidence for its capture context. Deployment decisions also need an observation of the expected behavior. A change may still be replicating, waiting for policy refresh, or waiting for a foreground event such as sign-in. These are separate explanations that need evidence.

### Exhibit P2

These records cover a training copy of the relief desk in the same fictional department. Loopback is in Merge mode. Screen saver and password protection are enabled. All settings below are in the user section.

| Source | Evidence |
| --- | --- |
| Rights and links export, 06:02 | North Screen, 10 minutes, enforced at North domain. Relief Screen, 5 minutes, ordinary link at Relief. Both policies eligible. Relief blocks inheritance. |
| Modeling request, 06:05 | Candidate configuration modeled with North Screen link set to ordinary. Prediction for Mina at training relief desk is 5 minutes. |
| Results, 06:08 | Mina at training relief desk. North Screen wins. Timeout is 10 minutes. |

The model answers a proposal. In the recorded configuration, North Screen survives the block and takes precedence. The ten-minute result and the proposed five-minute result can both be reported accurately when attached to their sources. If five minutes is required, ask the policy owner to review an approved narrow change and plan comparisons before rolling it out. Turning off Enforced can affect every eligible descendant of that link.

> [!TIP]
> When a report lacks the target, timestamp, or processing context, record the gap. Get a matching Results capture before attributing the discrepancy to delay.

For a guided comparison, identify the single modeling input that differs from the export and name the ordinary link still eligible at Relief. Then record a hypothetical change to the exhibit in **Notes**. Assume North Screen is ordinary, Block Inheritance is still on, the computer has processed the current policy, and the Relief Screen filter matches only the primary relief computer. The backup computer is also in Desks → Relief. Merge still applies. Mina remains in Staff, where Staff Screen is eligible and sets 15 minutes. On her ordinary user path North Screen is also eligible, linked at the domain. No other timeout policies apply. Write the winner on the user path, then check whether the computer path contributes a replacement. Predict the resulting setting. Describe a separate observation that would confirm the actual lock behavior.

Try [the policy decisions](#policy-check). In [Microsoft's guide to Modeling and Results](https://learn.microsoft.com/en-us/windows-server/identity/ad-ds/manage/group-policy/group-policy-modeling-results), compare what each report measures.
