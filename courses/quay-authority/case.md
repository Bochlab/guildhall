## Read the 06:20 handover

Allow six minutes on this page and return to it as a reference. All times are on the same fictional review day in UTC. A snapshot is a point-in-time statement about a recorded configuration. An approval describes intended work. A receipt describes one observed outcome. Match scope and time before using one to corroborate another.

| Approval | Decision owner | Required operation |
| --- | --- | --- |
| A1 | Identity | Desk Support may reset dispatch staff accounts. Dispatch supervisors approve roster changes. Profile Clerks maintain the telephone field. |
| A2 | Endpoint | Policy Editors may edit Relief Baseline settings. Site Control links approved policies to Relief Desks only. Endpoint Recovery can recover local administrator access on those desks. |
| A3 | Service owners | Manifest Desk reads and preserves each dispatch clerk's identity at Manifest SQL. The archive refresh uses its own reporting identity. Rate Board shows a public tariff using a service identity. |
| A4 | Device lifecycle | Provisioning stages an approved replacement desk in Relief Desks. Enrollment joins it through the approved computer-account reuse process. No general employee joins. |
| A5 | Data owners | Mina reads today's departure list. RosterImport can run the prepare procedure inside Sailings. ArchiveRefresh reads a single summary view in VoyageArchive. FileDrop delivers a signed totals file to the approved receiver. |

## Directory and device extracts

At 06:20, Identity supplied D1–D6 and Endpoint supplied P1–P2 and J1. Organizational units (OUs) are directory containers used to group objects for administration.

| ID | Recorded source and scope |
| --- | --- |
| D1 | Desk Support has Reset Password on user objects inherited from the Dispatch Staff OU. The same reset right is explicitly present on the Manifest Desk service user after a retired handover. |
| D2 | Profile Clerks inherit GenericWrite on Dispatch Staff users. One separate explicit ACE grants Profile Clerks GenericAll on the seasonal user's object. |
| D3 | Roster Temps have WriteOwner on Dispatch Supervisors. The recorded owner is Identity Custodians. The group's membership controls who may approve roster changes. |
| D4 | Roster Clerks have WriteDacl on Dispatch Supervisors. They have direct write to the member attribute on ManifestEditors. Relief Volunteers have validated Self-Membership on ManifestEditors. A retired group nesting still puts one Roster Clerk in Roster Temps. |
| D5 | Device Triage inherits GenericAll on computer objects from parent North Endpoints, reaching Relief Desks and Terminal Servers. Approved work is asset-tag maintenance on Relief Desks. The replacement desk requires normal computer self-maintenance. |
| D6 | In Relief Desks, Endpoint Recovery and First Line have inherited all extended rights on computer objects. Windows Local Administrator Password Solution (LAPS) records are encrypted for Endpoint Recovery. The Terminal Servers OU has a separate recovery policy. Neither readership observations nor group expansion are attached. |
| P1 | Policy Editors have settings edit on Relief Baseline. Temp Rollout has GenericWrite and WriteDacl on its directory object. The matching SYSVOL permissions and version are missing. |
| P2 | Relief Baseline has enabled links at Relief Desks and Terminal Servers. A second export confirms the desk setting. The packet lacks an effective-policy report for servers. |
| J1 | The north domain's machine-account quota is zero. Device Triage also has create-computer rights on North Endpoints. Provisioning staged Relay-27 under Relief Desks. Enrollment's reuse ticket names Origin Custodians as an approved owner. Recorded owner is Old Imaging. |

## Service and data extracts

At 06:22, the service desk supplied S1–S4. The front end receives the user request. The back end supplies the data. Kerberos identifies a service by its service principal name (SPN). These short labels stand for approved service identities in the case records.

| ID | Recorded source and scope |
| --- | --- |
| S1 | Rate Board uses unconstrained delegation. Its owner confirms public tariff data should be retrieved under Rate Board's own service identity. |
| S2 | Manifest Desk uses traditional constrained delegation, Kerberos only. Its target list contains Manifest SQL and Retired Schedule. Inbound sign-in at the desk is Kerberos. |
| S3 | Voice Dispatch uses traditional constrained delegation with protocol transition to Manifest SQL. Its retired gateway formerly used a different inbound authentication method. The approval expired and today's inbound authentication record is absent. |
| S4 | In a separate reporting handoff, the Archive Intake service account permits Manifest Connector and Old Writer through resource-based constrained delegation. Archive owner approval names only Manifest Connector. The ordinary refresh in A3 uses ArchiveRefresh and its SQL mapping, a separate job. |

At 06:25, Data Custody supplied Q1–Q7.

| ID | Recorded source and scope |
| --- | --- |
| Q1 | On Manifest SQL, ReportOperators can impersonate the ScheduleAdmin login. The role's ticket approves summary reads. In Sailings, RosterImport may impersonate RosterOwner, a broadly privileged database user. Its ticket approves one in-database procedure. |
| Q2 | On `castelblack`, one outbound New Technology LAN Manager protocol (NTLM) audit record at 06:23 names an unapproved remote destination. The recorded principal is the same Windows account used by Manifest SQL and Agent. The application, request and disposition fields are absent. |
| Q3 | Manifest SQL and SQL Server Agent share OpsEngine, a Windows account with local administrator membership. FileDrop is scheduled through Agent. Its file share and delivery rights are approved. Both reporting instances require separate service identity review. |
| Q4 | The ArchiveRoute linked server maps ArchiveRefresh explicitly to VoyageSummary. Unmapped local logins share DefaultBridge. The archive owner records VoyageSummary as reading one view and DefaultBridge as a database writer. Outbound remote procedure calls (RPC Out) are enabled. The ticket approves views only. |
| Q5 | A connection receipt shows encryption but gives no peer-certificate validation result. The reporting owner has no record of the current provider version. |
| Q6 | Manifest SQL lists `xp_cmdshell` active. A retired file-export ticket mentioned it. FileDrop's current dependency record is unsigned. |
| Q7 | Sailings has `TRUSTWORTHY` on and its database owner is a sysadmin login. A module-dependency summary omits the month-end run. |

## Hold the uncertain claims

At 06:30 Mina reads the departure list. ArchiveRefresh reports a new summary. FileDrop's delivery receipt is still pending. These are supplied observations in the initial state. The later receipts on the [review page](#review) describe a separate proposed candidate. In your notes, mark one finding supported by a configuration record and one causal claim you would leave open. Then [review directory rights](#directory).
