# Active Directory security with GOAD

Instructor review drafts for Guildhall. Each subdirectory contains one Forge project. Keep the authoring archive private. Its YAML includes grading criteria, feedback and answer keys. Learners use the published player and learner packages. Nothing in this folder belongs in the one-click starter library.

## Learn independently

In **Learn → Courses**, open a card to preview the outline and Range requirements. **Start Course** opens the first available Unit. **Save for later** keeps a link on Home in this browser. Neither option launches a Range.

**Learn → Paths** lists Class Campaigns and self-paced sequences. The two GOAD plans also work as independent paths. Three shorter routes focus on system administration, application identity for developers and security assessment. Each route appears when its Courses are approved and Public. Learners can take them in any order. Keep the Course author files and rubrics with staff.

## Pick one Course

Begin with [GOAD foundations](quay-directory/desk.md) for a self-paced introduction. For an independent case, try [SCCM](quay-sccm/handoff.md). You can finish either without launching its optional practice Range. Approve the referenced design before releasing the Course. Import just the project you want in Forge, review and approve the release, then make it Public for Trainees or grant access privately. For example, from the repository root:

```sh
tar -czf goad-foundations.tar.gz courses/quay-directory
```

Every Course includes a Range Unit and carries the Active Directory tag. In Learn, select **Range** at the bottom right of the outline or a lesson to start deployment while reading. Return to the same control for access and choose **Open Range Unit** for instructions, Checks and Submit. Wait for approval before making changes.

Eleven Courses offer **Optional practice**. [Limit delegated authority](quay-authority/desk.md) offers two choices from the first lesson. Choose GOAD-Light for directory permissions or MINILAB for file permissions. Approve both designs before releasing that Course. Learners can use Hints and earn a Debrief without changing their Course result or Campaign marks. The other nine retain their required practical. Each Course keeps its own Quiz rules. The Campaign plans, schedules and portfolio rubrics below are optional. Assign a Campaign only when a Class should unlock Courses in order.

## Prepare the designs

The repository root is a [Ludus Source](https://docs.ludus.cloud/docs/using-ludus/sources/). It includes seven defensive adaptations of GOAD directory environments. The root [source.yml](../source.yml), [blueprints](../blueprints) and [Ansible roles](../ansible/roles) also work independently of the Courses.

For Git imports, [link this repository in Forge or add it in Ludus](../docs/ludus.md#browse-sources). For an offline import, create separate archives at the root of a clean checkout. The first contains only native Ludus content, license and notices. The second goes to the instructor.

```sh
tar -czf directory-labs.tar.gz source.yml blueprints ansible LICENSE NOTICE
tar -czf instructor-projects.tar.gz courses/quay-* courses/minilab-practical courses/forest-practical courses/ws01-practical courses/lx01-practical courses/wazuh-practical
```

For standalone use, run `ludus source add ./directory-labs.tar.gz` in an interactive terminal. Review the designs and dependencies before choosing what to install. On a connected Guildhall server, an Admin can inspect registered catalogs under **Admin → Range Library → Sources** or **Forge → Ranges → Browse Ludus Sources**. That view is read-only.

For a Guildhall-managed class, bring the designs into **Forge → Ranges → Bring in files** and follow the regular dependency and release review. Use an isolated training server. Never attach a second provisioner to a Guildhall-managed Range.

| Design ID | Scope and dependency |
| --- | --- |
| quay-mini | One Windows Server 2022 controller and the local quay_manifest role. Includes two synthetic change tickets. |
| goad-light | Three Windows Server 2022 guests. Uses badsectorlabs.ludus_windows_utils 1.2.0 for the child domain and member join. No application fixtures. |
| minilab | Server 2019 and a Windows 10 Enterprise 22H2 workstation. Check licensing and support for these isolated legacy images. |
| goad-forest | Five Server 2022 guests across three domains and two forests. Uses the same pinned collection as Light for the child, member and forest trust. Directory services only. |
| goad-ws01 | GOAD-Mini with the [WS01 extension](https://github.com/Orange-Cyberdefense/GOAD/tree/74af01eb9916e524557b3e73f390cb670f403ea1/extensions/ws01). Server 2022 and a Windows 10 Enterprise 22H2 member. Uses native Ludus domain provisioning and retains the workstation identity, size and placement. Check image rights and support. |
| goad-lx01 | GOAD-Mini with the [lx01 Linux member](../ansible/roles/guildhall_lx01/README.md). Server 2022 and Ubuntu 22.04 amd64. Review the local role and its Ubuntu snapshot dependency. |
| goad-wazuh | GOAD-Mini with a [Wazuh manager and sensor](../ansible/roles/guildhall_wazuh/README.md). Server 2022 and Ubuntu 22.04 amd64. Review publisher verification and staging requirements. |
| goad | Separate upstream [Bad Sector Labs GOAD](https://github.com/badsectorlabs/ludus-source-bsl/tree/994345d399d88ddb01f7d681c74cc73a8ec6fedc/blueprints/goad) 1.1.35. Optional replacement environment for the root-controller exercise. The semester version uses the tested GOAD-Light root instead. |

Mini and Light cover the six core Courses. Specialist Courses use Mini or MINILAB for optional practice. The five standalone practicals each require their named design. SCCM, NHA and certificate case files remain supplied exhibits. The practice desktops let learners check related evidence without deploying those applications. The full design remains in its independently licensed upstream Source. Keep its training credentials outside this repository. For Forge review of this revision, the unversioned upstream requirements need the explicit pins in [the dependency list](goad-requirements.yml). Review updates before changing pins. Instructors must verify guest readiness, audit coverage, access, isolation and reset on their own copies before class. Neither the standard GOAD provider fragments nor optional Exchange and monitoring fragments install those applications on their own.

### Before approving the separate full GOAD design

1. Check the network policy. The [upstream configuration](https://github.com/badsectorlabs/ludus-source-bsl/blob/994345d399d88ddb01f7d681c74cc73a8ec6fedc/blueprints/goad/range-config.yml) omits a network block. The [Ludus 2.3.11 schema](https://gitlab.com/badsectorlabs/ludus/-/blob/0eae8f020521d01c6380eae46418b440317cdadb/ludus-server/ansible/user-files/range-config.jsonschema#L123-138) defaults to allowing external and inter-VLAN traffic. Require explicit isolation and verify it on the reviewed copy.
2. Confirm the institution has approved the edition, media and unattended installation. The pinned [database role](https://github.com/badsectorlabs/ludus_mssql/blob/cfc94955ab6b48d4c89776b3398519c3213b6cf4/defaults/main.yml#L6-L16) selects SQL Server 2019 Standard from a third-party archive. Its [setup template](https://github.com/badsectorlabs/ludus_mssql/blob/cfc94955ab6b48d4c89776b3398519c3213b6cf4/templates/sqlsrv_2019_config.ini.j2) accepts the license terms automatically.
3. Verify approved installation media on the controller and each destination. The [download task](https://github.com/badsectorlabs/ludus_mssql/blob/cfc94955ab6b48d4c89776b3398519c3213b6cf4/tasks/download-mssql.yml) skips a file that already exists. Keep the full design pending until these checks pass. The required semester labs can proceed with Mini and Light.

## Organize a Campaign

Bring the second archive into Forge. Inspect the player, quiz feedback and test runs before submitting releases. Once approved for delivery, open **Teach → Assignments → New Campaign → Load a Campaign plan**. Choose [campaign.json](campaign.json), review the six live Courses below and select **Use plan**. This fills the title, goal and Course order locally. Choose one Class and any dates. Select **Assign Campaign** only after checking the roster and order. The selected Class and the order of those Courses stay fixed. Class membership can change. If a release is unavailable, check the Course slug and approval in Forge. The plan never skips a step.

| Weeks | Project | Submission |
| --- | --- | --- |
| 1–2 | quay-directory | Two-forest map and support decision |
| 3–4 | quay-session | Sign-in sequence and access decision |
| 5–7 | quay-boundaries | Policy review and membership recovery |
| 8–9 | quay-evidence | Source event ledger and technical handoff |
| 10–12 | quay-recovery | Remediation, continuity tests and recovery plan |
| 13–15 | quay-board | GOAD-variant-1 analysis, Mini rehearsal and defense |

Offer the other projects individually after the evidence unit. The MINILAB, SCCM, NHA, DRACARYS and TEMPLATE studies teach from supplied records. The protocols, PKI, authority and endpoint studies revisit GOAD from four technical perspectives. Each uses the project name for the reference topology. The organization, decisions, identities and telemetry are original teaching examples. No student needs to run an attack or follow an external walkthrough.

## Optional live practice

Assign the following separately from the two Campaigns. Both Checks in each Range Unit must pass. A first-stage result earns 40 of 100 points. A learner can correct the local evidence and submit again. Check the actual Attempt for a technical failure before interpreting a zero.

| Course | When to use it | Preflight |
| --- | --- | --- |
| [MINILAB](minilab-practical/guide.md) | After the event ledger. Distinguish a configured join, current machine relationship and local startup record. | Check WS01, the member secure channel and the latest Kernel-General startup event. |
| [GOAD forest trust](forest-practical/ticket.md) | After the permissions seminar. Check what a local trust record establishes about cross-forest access. | Check both roots and name resolution. Allow access to DC01 only inside the disposable lab. |
| [GOAD WS01](ws01-practical/guide.md) | After the event ledger. Separate a computer policy startup run from the current firewall configuration. | On casterlyrock, check a matched 4000 and 8000 activity in the Group Policy Operational log and read the Domain profile in ActiveStore. |
| [GOAD lx01](lx01-practical/guide.md) | After event analysis. Separate a Linux lookup, a machine test and a service decision. | Verify the dated Ubuntu receipt, one matching address and enabled directory objects from the Windows desk. |
| [GOAD Wazuh](wazuh-practical/guide.md) | After the event ledger. Match the affected member and both changes to manager alerts. | Confirm two fresh records and two matching alerts. The manager runs without an indexer, dashboard or notification service. |

**Workstation readiness.** MINILAB and GOAD WS01 require a working member connection before Submit. In Forge, check **Checks → Domain connection before Submit** on each Range Unit. After Reset, the desktop can open before Windows confirms the domain. A refusal creates no Attempt. Preserve the learner’s work, pause the timer and recheck the seat. Use a verified spare for persistent failures. The existing two Checks still award 40 and 60 points. A pass cannot certify ongoing domain health.

For an Arena exercise, start from a fresh design copy in the Forge. Under **Network → Preview a variant** review the proposed address changes, then save, test and review the draft before assigning it. Use the same reviewed revision throughout a leaderboard. This changes addresses only. Keep the task, time and scoring comparable across participants.

## Assess in Guildhall

An Admin or an Instructor of the assigned Class reviews portfolios. Reviewers must stay off that Class’s learner roster. In **Teach → Assignments**, open the six-Course Campaign. Under **Campaign assessment**, choose [goad-rubric.json](goad-rubric.json), select **Review rubric**, verify the criteria and choose **Attach rubric**. The file is a public grading contract. Keep faculty solutions out of it. Rubrics attach once and stay with the Campaign. Keep both rubric files beside the author archive and out of the Ludus Source.

Students can use **Notebook** in every Course. **Notes** and **Report** autosave privately. For a graded Campaign, open the assigned Path in **Learn → Paths**. Under **Campaign assessment** after the last Course, choose **Open portfolio** if closed, then **Add Course report**. Use **Edit copy** to trim or redact the text before **Add to portfolio**. Keep earlier sections, redact the combined text and choose **Submit portfolio**. In Teach, choose the learner and mark the evidence. **Save draft** shares the review with other eligible reviewers. The learner cannot see that draft. **Share feedback** leaves the submission open. Ask for approval references in the portfolio before marking change work. On resubmission check the previous review before carrying scores forward. Record verification checks afresh.

Use **Release grade** after checking practical evidence and the defense. A release locks the portfolio even if missing scores leave the result pending. **Return to draft** hides the result and its feedback. A separately shared note stays visible. Learners can resubmit only during the Campaign window. Due is a reminder. Guildhall calculates the weighted result independently of Course progress. See [grading](../docs/dev/grading.md#campaign-assessment).

For the full specialist sequence load [electives.json](electives.json) in a separate New Campaign. Verify the order of `quay-minilab`, `quay-sccm`, `quay-nha`, `quay-dracarys`, `quay-template`, `quay-protocols`, `quay-pki`, `quay-authority` and `quay-endpoint`. Attach [goad-electives.json](goad-electives.json) there. Each case contributes 10% and the nine Quizzes together contribute 10%. Keep the core grade independent.

## Source credit

Topology references include [Orange Cyberdefense GOAD](https://github.com/Orange-Cyberdefense/GOAD/tree/74af01eb9916e524557b3e73f390cb670f403ea1) and [Dreadnode DreadGOAD](https://github.com/dreadnode/DreadGOAD/tree/b67716870bc69a1bc86f29f4afbcf6ff40d278dc). Both projects have their own GPL licenses. Course diagrams, exhibits and pixel artwork were authored for this draft. Three cropped Windows administration captures show synthetic data in the isolated pilot. Microsoft retains rights to the interface. Review campus redistribution terms before distributing copies. Do not redistribute guest images or licensed media.
