# Before a class graded on Windows

Range Units with Checks on Windows VMs depend on three things outside Guildhall. Look at them on the Ludus host a day before the class, and after each Ludus upgrade. Looking changes nothing.

## Each person's ansible.windows

Guildhall grades Windows with the `ansible.windows` in the person's own Ludus scope, and Ludus 2.3.11 puts 2.7.0 there. With Guildhall's Ludus key in `LUDUS_API_KEY`:

```sh
hdr() { printf 'X-API-KEY: %s\n' "$LUDUS_API_KEY"; }   # on stdin, so the key never shows in the process list
for u in $(hdr | curl -skf -H @- https://127.0.0.1:8080/api/v2/user/all | jq -r '.[].userID'); do
  echo "$u $(hdr | curl -skf -H @- "https://127.0.0.1:8080/api/v2/ansible?userID=$u" |
    jq -r '[.[] | select(.type == "collection" and .name == "ansible.windows" and (.global | not)) | .version][0]')"
done
```

Each line should end in `2.7.0`. `null` means the person has none, and an empty end that Ludus did not answer, so ask again. The People page shows the same as `ansible.windows stock`, `changed`, `missing` or `unknown`, from the person's last Windows launch.

A `changed` copy refuses that person's Windows launches, and `missing` or `unknown` refuses Windows Exams. To put Ludus's version back:

```sh
ludus --user <userID> ansible collection add ansible.windows --version 2.7.0 --force
```

## Check a domain member

In an ordinary Course’s Range Unit, open **Checks > Domain connection before Submit** and choose a Windows domain member with a state Check in that Unit. In YAML, set `require_domain` to that Check’s exact VM name. Verify with a learner Submit, including after Reset. Guildhall requires a working connection to the expected domain before recording an Attempt. For a persistent refusal, see [Troubleshooting](troubleshooting.md#submit-cannot-confirm-the-workstations-domain-connection).

## Who sits an Exam

Every Exam with a Range Unit, on Linux too, needs a Ludus user that Guildhall made and whose key nobody has. Guildhall refuses one that an Admin linked, and one whose key was asked for on Profile. Give such a person a fresh one:

1. On People, disable them.
2. Press the button by their Ludus user: **Delete Ludus user and Ranges**, or **Destroy Ranges and unlink** for a linked one. Work on those Ranges is lost. Do not press Delete, which removes the person.
3. When their Ludus user is gone from the page, enable them again. Their next launch makes a new one.

## What the VMs download

**The package cache.** If the Ludus host runs one, Windows VMs install Chocolatey packages through it. Ask it for a package as a VM does:

```sh
curl -s -o /dev/null -w '%{http_code}\n' "http://192.0.2.2:8081/repository/chocolatey/FindPackagesById()?id=%27googlechrome%27"
```

`200` is ready, and `000` means that no cache runs there, so VMs download from the internet. For `502`, see [Troubleshooting](troubleshooting.md#windows-vms-fail-to-install-chocolatey-packages-502).

**Sysmon.** A Check on `sysmon` events needs the version Guildhall knows. The Ludus host downloads it once and keeps it:

```sh
ls /opt/ludus/resources/guildhall_grader/                                         # a kept copy is enough
curl -sfL https://download.sysinternals.com/files/Sysmon.zip | sha256sum          # else this must be the pinned one
```

The pinned one is `guildhall_grader_sysmon_sha256` in [the grader role](../internal/grader/guildhall_grader/defaults/main.yml) of your release, and the kept file has its first 12 characters in its name. If neither fits, see [Troubleshooting](troubleshooting.md#a-deploy-fails-at-the-sysmon-download-checksum-mismatch).
