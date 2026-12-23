# Sample content

Range designs and Courses that fill a Guildhall for a look around, and that the browser tests load. They are examples of the form, not lessons: for a real start use [`starter/`](../../starter/README.md).

- Every Range design is a plain set of VMs on templates of Ludus 2.3.11, with no vulnerabilities. Each is a real config and deploys as it is.
- Every Course has an intro page and one Range Unit with one flag Check.

Upload this folder as an archive in the Forge (`tar czf demo.tar.gz -C test/demo . -C ../../starter ansible`, as the desktops use its xrdp role), then publish the Range designs before the Courses. The browser test server loads it when `GUILDHALL_E2E_DEMO=1` is set.
