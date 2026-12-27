---
name: guildhall-range-design
description: Design, check, and prove a Guildhall Range design, the virtual machines and networks a learner works on. Use when asked to write or change a Range design, its range config, or a role it brings.
---

# Designing a Range

A Range design is a folder `blueprints/<id>/` that says which virtual machines a learner gets, on which networks, and what is set up on them. What its files must hold, and the templates and roles of your server, are in Guildhall's instructions: read those first. This is how to make a good one.

## 1. Start from what the learner does

Write one line for each thing the learner will do, and beside it what proves it. Only then choose machines. A machine that no line needs goes.

- **One machine is often enough.** A Course on files, permissions or a shell needs one Linux VM.
- **A Workstation** is the VM people work from in the browser. Add one when the work needs a desktop or tools, such as Kali against a target. Without one, people need WireGuard and an SSH program on their own computer.
- **The target is never the Workstation** when getting into it is the exercise: the page shows the Workstation's login.
- **An existing design** may already fit. Use it, and make no second one like it.

### Reuse a published lab

For a shareable Ludus Source, put the Source manifest at the repository root and bundle the blueprints, local roles and required templates in their native directories. Keep Courses and answer keys out of the upload. Register a clean archive, inspect its catalog and check that Forge imports the same Range designs. A Source registration alone verifies neither installation nor deployment.

Read the provider configuration and its provisioning steps at the same revision. A list of VMs can depend on a second playbook after deployment. Guildhall runs the roles in the Range design. A booted server alone cannot establish that a domain, application or log source exists. Use a native design when available. Pin every role and collection version in `requirements.yml`, including dependencies omitted by an upstream example. Check role order and cross-machine dependencies before dropping a VM. Keep license notices with reviewed source and secrets outside the project.

Verify the expected hostname, domain, service and an ordinary application result on the actual build. Record which version you tested. After Reset, verify the starting state again and confirm the learner can connect. For an extension, check for repeated VM names, addresses and dependencies as well as the extra memory. Each learner gets a fresh Range per Range Unit.

## 2. Count what it costs

Every learner gets a Range of their own, so a class of ten needs ten times this at once.

| Part | Memory | Time to deploy |
| --- | --- | --- |
| The router, in every Range | 2 GB | with one Linux VM about 4 minutes in all |
| A small Debian or Ubuntu server | 2 GB | |
| A Kali desktop | 4 GB | |
| Windows Server | 4 GB | 6 to 9 minutes |
| A domain controller | 4 GB | about 18 minutes |
| Windows 11 | 4 GB, better 8 | half an hour and more in a domain |

Two CPUs are enough for most VMs, four for a desktop. `ram_gb` is a whole number. Each role adds its own time, and more when it downloads. Tell the person the sum of the memory and the time the test run took.

For a class, rehearse several independent copies together. Record each launch, the first successful deployment and the first successful learner task separately. Count the router and any spare copy. During setup the VM list can change between reads. Verify the final names, roles and allocations against the design. Report configured memory separately from samples of memory in use. A working desktop can precede directory readiness.

## 3. Lay out the networks

- Range number N owns `10.N.0.0/16`. A VM's address is `10.N.<vlan>.<ip_last_octet>`, so N differs for every Range. Never write a whole address into a file, a page or a Check. Say "the address of the server on the map", or use the VM's hostname where the lab has DNS.
- One VLAN for each zone that a firewall should separate, such as the learner, the servers and the inner network. Machines on one VLAN always reach each other.
- Between VLANs everything is open unless you say otherwise. For a lab with more than one, close it and open what the exercise needs:

```yaml
network:
  inter_vlan_default: REJECT
  rules:
    - name: The Workstation reaches the web server
      vlan_src: 99
      vlan_dst: 10
      ip_last_octet_dst: 11     # optional: this one machine
      protocol: tcp             # tcp, udp, icmp or all
      ports: "80,443"           # one, a list, a range as 8000:8100, or all
      action: ACCEPT
```

- A rule goes one way. Answers to an open connection pass, but a target that must call back to the learner needs a rule of its own.
- Internet access is open by default. Set `external_default: REJECT` for an isolated exercise. Supply dependencies in the template or have a reviewed role verify them on the Ansible controller and copy them into the guest. Test installation with guest internet access closed.
- A learner on WireGuard reaches every VM of their Range, whatever the rules between VLANs say. Do not build a proof on "only the first server can reach this one" alone.

## 4. Write the machines

```yaml
ludus:
  - vm_name: "{{ range_id }}-web"
    hostname: "{{ range_id }}-web"
    template: debian-13-x64-server-template    # one of the server's own, spelled as the instructions list it
    vlan: 10
    ip_last_octet: 11
    ram_gb: 2
    cpus: 2
    linux: true                                # leave it out for Windows
    roles:
      - hidden_files                           # a folder in ansible/roles
    role_vars:
      hidden_files_folder: /srv/archive
```

- A Linux desktop that is the Workstation, such as Kali, needs `guildhall_xrdp` in its `roles`, for remote desktop. Copy the role's folder, `ansible/roles/guildhall_xrdp`, from the ready-made `kali-desktop` into your project.
- Name each VM by what it is, with `{{ range_id }}-` in front: every Range on the server needs its own names. Keep what follows to 8 characters on Windows, which cuts a name after 15.
- A Windows VM takes `windows: {sysprep: false}`. Set it to `true` when two VMs of one domain come from the same template, as they would share an identity.
- A domain needs one VM with `domain: {fqdn: guild.test, role: primary-dc}` and others with `role: member`. Ludus makes the accounts `domainadmin` and `domainuser`, both with the password `password`.
- Templates sign in with a login that everybody knows: `debian`/`debian`, `kali`/`kali` and `localuser`/`password` on Windows, all with admin rights. That suits a first lesson, where the page gives it to the learner. Where getting in or getting more rights is the exercise, it is a way around it: say so to the person.

## 5. Set things up with a role

What the templates do not have comes from an Ansible role in the project, `ansible/roles/<name>/`. New roles run on the Ludus host, so an Admin approves them before a test run too. Keep a role short enough that a person reads it.

```yaml
# ansible/roles/hidden_files/meta/main.yml
galaxy_info:
  description: A folder with hidden files to find.
```

```yaml
# ansible/roles/hidden_files/tasks/main.yml
- name: Make the hidden folder
  ansible.builtin.file:
    path: "{{ hidden_files_folder }}/.old"
    state: directory
    mode: "0755"
  become: true
```

- Use `ansible.builtin` modules first. For Windows, `ansible.windows` is there.
- Name every variable after the role, and give it a default in `defaults/main.yml`.
- Pin what it downloads to a version, and check its sum with `checksum:`. Prefer packages of the distribution.
- Check cached files and existing copies on each guest against the approved digest. A download skipped because the file exists also skips any check inside that task. Review the source of installation media and confirm authority for any unattended license acceptance before approving a role.
- A role must give the same machine when it runs twice.
- An approved role of the server is used by copying its folder into the project unchanged. Then nobody has to approve it again.
- Write no answer into a role's name, a file name a learner sees early, or a login banner.

## 6. Put a secret in, and prove the work

Guildhall writes the secret of a `seeded_flag` itself, a new one for each Range, after your roles have run. Your role makes the place for it:

- **Anyone on the VM may read it** (mode 0644), unless its folder keeps them out. To prove that someone became root, use `/root/...`. To prove another account, have the role make a folder of that account with mode `0700` first.
- **Hide it by its place, not by its name.** Tell the learner the file's name, never its path, when finding it is the exercise.
- **On Windows** use a folder that the role made with rights for one account only.
- Passwords and answers in a role are the same in every Range, and in everybody's copy of it. A proof for one learner needs a `seeded_flag`, or a `state` or `events` Check of what they did.

## 7. Prove the design

1. Check finds nothing wrong.
2. Its test run deploys and passes. Sign in to each VM and look: is what your role made there, and does each firewall rule open and close what it should?
3. Note the memory and the time, and tell the person.
4. A person publishes it. Only then can a Course that uses it be released.

Change a published design with care: raise its `version`, and test the Courses on it again, as a Check names its VMs.

## Rehearse an Arena address variant

Use a distinct draft per round. In Network, choose **Preview a variant** on the original single-VLAN copy. Keep both network defaults at REJECT. Review the VM names, last two octets, role references, Workstation, separate role files and every learner instruction that mentions an address. Resolve complex routing and unsupported references in the design itself. Never remove an isolation rule just to make a preview available.

Record the source revision, round number and final reviewed revision for a replay. Check scope and dependency pins again. Test each named peer from its assigned guest, including both sides of any trust, before testing the rubric. A local trust record alone proves neither remote health nor permission. Test computer secure channels on members. Measure clean, partial, stale and corrected evidence in separate Submits. One leaderboard uses one revision.

## Verify a directory member

An upstream provider may only allocate the VM. Check where its installer joins the member and registers its name. Use both a direct DNS query and the guest operating system’s normal lookup. For isolated guests, stage reviewed packages from signed indexes on the Ansible controller, pin each digest and remove the staging files. Test a clean image with the intended firewall rules.

Record when a machine authenticated, when a name resolved and which service authorized a session. Each observation answers a different question. A restored file can describe an earlier successful join. Repeat the live member check after Reset whenever the assignment requires current membership.

## Verify an event pipeline

Define the source, receiving service and final recipient separately. Scope a disposable sensor to the training objects and event types. Protect its registration material on both guests and in automation output. Keep the test inside one assigned Range.

Record a cutoff before the approved change. Poll for fresh records with that same cutoff and a bounded wait. Match the source computer, channel, provider, event type, occurrence and affected objects. Prove the expected pair reached the receiver. A running service alone cannot establish this. Test once on a clean deployment after any repair. Distinguish a stored extract from a new observation after Reset.
