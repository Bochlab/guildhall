# GOAD-Mini group monitoring

Use only with the [goad-wazuh blueprint](../../../blueprints/goad-wazuh/blueprint.yml) on disposable guests. It follows the [GOAD extension's guest placement](https://github.com/Orange-Cyberdefense/GOAD/tree/74af01eb9916e524557b3e73f390cb670f403ea1/extensions/wazuh) and uses an original installer. The Windows controller doubles as the review desk. Ubuntu 22.04 amd64 runs a local Wazuh manager. There is no indexer, dashboard or notification test.

## Before deployment

- Approve both images and the vendor terms. Require at least 4 GiB free on the Ubuntu volume containing /var. The Ansible controller needs temporary space and HTTPS access to packages.wazuh.com for about 646 MB per clean deployment. The guests need no external route.
- Review the two SHA-256 pins in tasks/main.yml for 4.14.12-1. For a package change, authenticate the Debian InRelease signature against the independently verified vendor key, check the Packages index and package digest, and verify the MSI publisher, signing chain and timestamp. Recheck the Windows event filter and [rule mapping](https://github.com/wazuh/wazuh/blob/v4.14.12/ruleset/rules/0580-win-security_rules.xml) before changing the pins. Both transfers are verified again on their destination. This Source contains no vendor installers.
- Keep enrollment material private to the pair. Do not share a manager between students. The sensor configuration is intentionally narrow and replaces the agent settings on this training copy. Do not reuse it for general monitoring.

## Acceptance and cleanup

Provisioning checks a single connected agent. It temporarily adds a disabled exercise member to an empty, dedicated global security group and removes it. It waits for both Windows events and matching alerts before saving a reduced receipt on the Windows desk. The receipt describes that interval only. Avoid collecting raw logs, enrollment files or local identifiers in submissions.

Check the empty membership, disabled account, saved pair and clean submission paths after deployment or Reset. Recheck the directory and sensor separately before claiming current readiness. If any comparison fails, hold the seat for review. Remove the assigned Range through its owner when finished. Preserve the Attempt in Guildhall.
