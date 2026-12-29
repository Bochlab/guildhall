# Security

## Report a problem

Please report a vulnerability in private: on the repository's **Security** tab, choose [**Report a vulnerability**](https://github.com/Bochlab/guildhall/security/advisories/new). Do not open an issue for it.

Include the version or commit, the installation method, the impact and steps to reproduce with example data. Remove credentials, cookies, setup tokens, WireGuard configs, private addresses and personal data from logs and screenshots.

You get an answer within a week. For confirmed problems we coordinate the fix and disclosure with you. Let us know if you prefer to remain anonymous.

## Supported versions

Only the [newest release](https://github.com/Bochlab/guildhall/releases/latest) gets fixes. A problem on `main` counts too: name the commit from `git rev-parse HEAD`.

## Check what you downloaded

Verify **before** extracting files, running a wizard, installing or upgrading. Use a trusted checkout and a connected staging machine with Bash, GNU coreutils, Docker Buildx and a signed-in [GitHub CLI](https://cli.github.com/manual/gh_attestation_verify) supporting source ref and digest checks. Get the approved full commit independently from the reviewed release change. Check the tag against it. Choose an empty directory for the downloads.

```bash
set -euo pipefail
tag=v0.3.0-rc.1
commit=$(git rev-parse "$tag^{commit}")
test "$commit" = "${APPROVED_COMMIT:?set this to the reviewed 40-character revision}"
stage=$(mktemp -d)
gh release download "$tag" --repo Bochlab/guildhall --dir "$stage"
image=ghcr.io/bochlab/guildhall
digest=$(docker buildx imagetools inspect "$image:$tag" | awk '/^Digest:/ {print $2}')
scripts/verify-release.sh "$stage" "$tag" "$commit" "$digest"
```

The [verification script](scripts/verify-release.sh) checks the signed origin of checksums.txt and every file against the exact tag, commit and `Bochlab/guildhall/.github/workflows/release.yml`. It checks the payload checksums and verifies the image by digest. A checksum alone only detects damage. Stop on any mismatch, missing evidence or unavailable verifier. Keep the current service and data untouched. Recheck the release with its publisher through a trusted channel. Private builds can lack public attestations.

Install only from that verified directory. For Linux and Proxmox, use its archive and scripts instead of downloading them again. For Compose, copy env.example to a private .env and set `GUILDHALL_IMAGE=ghcr.io/bochlab/guildhall@sha256:…` with the verified digest. For Helm, use the verified chart and set image.tag to the version followed by @ and the digest, for example `v0.3.0-rc.1@sha256:…`.

For offline staging, carry the verified files and image in an OCI archive that preserves the manifest index. Record the approved revision, tag, checksum of checksums.txt and image digest separately on a trusted channel. At the destination verify that checksum first, then run `sha256sum --strict --check checksums.txt` inside the transferred directory. Check the imported index digest in the destination registry before using it. Never substitute a fresh tag lookup or a different platform image. Installation and normal operation need no ongoing connection to the verification service.

The licences of what is in a release are in `THIRD_PARTY_NOTICES.txt` of the archive, under `/usr/share/doc/guildhall` in the image, and at `/licenses.txt` of a running Guildhall.

## What counts

Guildhall holds an admin key of a Ludus server, runs other people's course packages and grades exams. These matter most:

- getting at that key, at another person's Range, answers or results, or at rights someone does not have;
- a course package that acts as the person who opened it;
- code that reaches the Ludus server without an Admin's approval;
- a grade or a record that is not true.

Ranges are vulnerable on purpose, so a hole in a Range VM is not one in Guildhall. A learner is often an administrator on such a VM and can change what it answers. [Grading](docs/dev/grading.md) says what a Check does and does not prove.

A problem in Ludus itself goes to [its project](https://gitlab.com/badsectorlabs/ludus).
