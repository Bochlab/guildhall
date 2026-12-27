## The operator can see the update group

A shore supervisor can open the approved update group in the console. They ask to schedule it for every relief desk. What evidence would show that the supervisor can take that action?

Allow five minutes. Configuration Manager uses **role-based administration** to determine which administrative users can perform which actions on which objects. An administrative user can be an individual account or a security group. Include applicable group grants when reviewing an individual's access.

| Component | Question to ask |
| --- | --- |
| Security role | Which operations does this role grant on the relevant object types? |
| Security scope | Which instances of securable objects, such as software update groups, are assigned to this scope? |
| Assigned collection | Which users or devices can this grant reach for the operation under review? |

A **software update group** is a set of updates managed together. A **deployment** targets a collection and specifies how and when clients should receive and enforce those updates. Configuration Manager separates update group access from collection access. A security scope named Shore could give access to specific update groups. To find the devices that a deployment would target, read the target collection's evaluated membership. Microsoft's built-in Software update manager role includes managing deployments and update groups. A local role name needs its own permissions record.

## Follow each applicable grant

A site can associate a role with specific scopes and collections. In that configuration, keep the associations together when reading several grants. When reviewing an assignment, establish the association mode and relevant permissions. Use this simplified export from a fictional signing desk.

| Grant for Elsie | Scope and assigned devices |
| --- | --- |
| Deploy approved updates | Shore scope, Test Desks collection |
| Read deployment status | Shore scope, Service Desks collection |

The approved update group carries the Shore scope. Elsie's first grant covers deployment to Test Desks. The second gives visibility into Service Desks. Moving the deployment action from the first row to the second row would give Elsie an authority the export never granted. Ask for any other applicable rows before concluding what Elsie can do.

### Predict both outcomes

For review, record an operation that should succeed and one that should be denied under the stated grants. Identify the principal and keep the update group the same while you change just the target. Then vary the update group scope and keep the target fixed. This gives a reviewer two different reasons a request could be denied.

Now suppose the supervisor can see a new update group because they inherited a reporting grant. What additional records would you request before agreeing that they can deploy it? Use your answer in [the authority Check](#check-authority).

Further reading [Microsoft's role-based administration overview](https://learn.microsoft.com/en-us/intune/configmgr/core/understand/fundamentals-of-role-based-administration).
