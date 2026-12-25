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
- The internet is open from every VM. `external_default: REJECT` closes it. Set-up needs it, so close it only when all that the roles need is in the template.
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
