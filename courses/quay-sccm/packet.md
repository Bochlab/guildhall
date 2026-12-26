## Inspect the release request

Allow five minutes to read the exhibits, then use them in group analysis. You are the review team at 03:30 on 17 July. All case times use fixed Coordinated Universal Time (UTC). These exports summarize fictional records. The records on this page and [the pilot page](#pilot) make up the North Quay packet.

### E1 The request and roster

Change CHG-42 requests that update group U-52 move from the completed observation period for pilot deployment D-41 to a proposed overnight wave, D-42. D-42 is a draft with no policy sent. Change control permits D-41 on the two spare dispatch desks and considers D-42 for the relief desk only. The coordinating operator must be delegated for the update group and target. A separate change reviewer signs after both pilot clients meet the acceptance rule. Only the dispatch supervisor can return a desk to operational duty.

| Device | Operational use |
| --- | --- |
| TERN-01 | Spare dispatch desk represented by CLIENT in this case |
| TERN-02 | Second spare dispatch desk |
| RELIEF-07 | Backup manifest desk needed at 02:45 on 18 July |
| RAMP-02 | Active ramp desk in service during the proposed wave |
| STORE-03 | Stores terminal outside the managed fleet limit |

### E2 The scoped grants

The export lists all grants for each named principal, including group grants. The site associates each role with the specific scope and collection on its row. The role descriptions summarize permissions relevant to this request. U-52 is assigned only to the Fleet Updates security scope.

| Principal and role | Scope | Assigned collection |
| --- | --- | --- |
| Imani, Pilot Operator with deploy and read | Fleet Updates | Pilot Ring C-11 |
| Imani, Wave Observer with status read only | Fleet Updates | Night Wave C-12 |
| Soren, Wave Operator with deploy and read | Fleet Updates | Night Wave C-12 |

### E3 The collection evaluation

| Collection record | Members or inputs |
| --- | --- |
| Fleet Managed, limiting collection for C-11 and C-12 | TERN-01, TERN-02, RELIEF-07, RAMP-02 |
| Pilot Ring C-11, evaluated 16 July at 19:00 | TERN-01, TERN-02 |
| Night Wave C-12, current rules | Include Wave Candidates, exclude Sailing Hold |
| Wave Candidates | RELIEF-07, RAMP-02, STORE-03 |
| Night Wave C-12, export of 16 July at 17:40 | RELIEF-07, RAMP-02 |
| Sailing Hold, evaluated 16 July at 17:55 | RAMP-02 |
| Night Wave C-12, export of 16 July at 18:05 | RELIEF-07 |

The 17:40 evaluation preceded the recorded Sailing Hold update. No later changes to these inputs are in this packet.

### Give the board two separate results

Start with Imani and U-52. Hold the action and scope fixed while comparing C-11 and C-12 in E2. Then compute the C-12 set from E3 and compare it with both exports. In **Notes**, name the candidate operator and the usable membership evidence at this review. Explain why changing the operator cannot repair a membership error. What record should be refreshed immediately before a later release decision? Try [the target Check](#check-target).

Further reading [Microsoft's guide to associating roles with specific scopes and collections](https://learn.microsoft.com/en-us/intune/configmgr/core/servers/deploy/configure/configure-role-based-administration).
