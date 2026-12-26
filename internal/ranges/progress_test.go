package ranges

import (
	"strings"
	"testing"

	"github.com/Bochlab/guildhall/internal/db"
)

const (
	linuxLab = `
ludus:
  - {vm_name: "{{ range_id }}-kali", hostname: kali, template: kali-x64-desktop-template, vlan: 10, ip_last_octet: 10, ram_gb: 4, cpus: 2, linux: true}
`
	domainLab = `
ludus:
  - {vm_name: "{{ range_id }}-DC01", hostname: DC01, template: win2022-server-x64-template, vlan: 10, ip_last_octet: 11, ram_gb: 4, cpus: 2, windows: {sysprep: true}, domain: {fqdn: corp.example, role: primary-dc}}
  - {vm_name: "{{ range_id }}-WS01", hostname: WS01, template: win11-22h2-x64-enterprise-template, vlan: 10, ip_last_octet: 21, ram_gb: 4, cpus: 2, windows: {sysprep: false, office_version: 2019}, domain: {fqdn: corp.example, role: member}, roles: [desk]}
`
	noDomainLab = `
ludus:
  - {vm_name: "{{ range_id }}-WS01", hostname: WS01, template: win11-22h2-x64-enterprise-template, vlan: 10, ip_last_octet: 21, ram_gb: 4, cpus: 2, windows: {sysprep: false}}
  - {vm_name: "{{ range_id }}-web", hostname: web, template: debian-12-x64-server-template, vlan: 10, ip_last_octet: 31, ram_gb: 2, cpus: 2, linux: {packages: [curl]}}
`
)

func TestTheStepsOfALaunchAreThoseItsDesignTakes(t *testing.T) {
	for _, tc := range []struct {
		name, config string
		roles, reset bool
		want         string
	}{
		{"one Linux VM", linuxLab, false, false, "create network vms start names"},
		{"one Linux VM with Checks", linuxLab, true, true, "create network vms start names lab snapshot"},
		{"a domain", domainLab, false, false, "create network vms start names sysprep domain windows join software lab"},
		{"Windows without a domain, and Linux with packages", noDomainLab, false, false, "create network vms start names windows software"},
	} {
		got, err := stepsOf(tc.config, tc.roles, tc.reset)
		if err != nil || strings.Join(got, " ") != tc.want {
			t.Errorf("%s: %v (%v), want %s", tc.name, got, err, tc.want)
		}
	}
}

func TestALaunchGoesOnlyOnByWhatTheLogNames(t *testing.T) {
	all, err := stepsOf(domainLab, false, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		log  string
		want string
	}{
		{"", ""},
		{"PLAY [Pre run checks] ****\n\nTASK [Gathering Facts] ***\nok: [localhost]\n", "Setting up the network"},
		{"PLAY [Deploy DC VMs] ****\nPLAY [Deploy non-DC VMs] ****\n", "Making the VMs"},
		// Plays Guildhall does not know, and a task that is named as a play is, change nothing.
		{"PLAY [Deploy DC VMs] ****\nPLAY [Something newer] ***\nTASK [Configure primary DC] ***\n", "Making the VMs"},
		{"PLAY [Configure primary DC] ****\nPLAY [Setup VLANs] ***\n", "Setting up the domain"},
	} {
		at, says := lastStep(all, tc.log), ""
		if at >= 0 {
			says = progress(db.Range{State: "deploying", Steps: all, Step: int32(at)}, 0).Says
		}
		if says != tc.want {
			t.Errorf("%q: %q, want %q", tc.log, says, tc.want)
		}
	}
	// A play of a step this design does not take.
	linux, _ := stepsOf(linuxLab, false, false)
	if at := lastStep(linux, "PLAY [Configure primary DC] ****\n"); at != -1 {
		t.Errorf("a Linux Range is at step %d of a domain", at)
	}
}

func TestWhyADeployFailedIsItsFirstCause(t *testing.T) {
	all, err := stepsOf(domainLab, false, false)
	if err != nil {
		t.Fatal(err)
	}
	const recap = "\nPLAY RECAP ****\nDC01                 : ok=9    changed=0    unreachable=0    failed=1    skipped=2    rescued=0    ignored=1   \n" +
		"WS01                 : ok=3    changed=0    unreachable=1    failed=0    skipped=2    rescued=1    ignored=0   \n" +
		"kali                 : ok=3    changed=0    unreachable=0    failed=0    skipped=2    rescued=1    ignored=0   \n"
	for _, tc := range []struct{ name, log, step, why string }{
		{"the cause, not what it took down",
			"PLAY [Sysprep Windows VMs] ***\nTASK [Run sysprep] ***\nfatal: [kali]: FAILED! => {\"msg\": \"rescued\"}\n" +
				"PLAY [Configure primary DC] ***\nTASK [Look for the forest] ***\nfatal: [DC01]: FAILED! => {\"msg\": \"no forest yet\"}\n...ignoring\n" +
				"TASK [Promote it] ***\nfatal: [DC01]: FAILED! => {\"changed\": false, \"msg\": \"The password does not meet\\nthe rules\"}\n" +
				"PLAY [Domain join Windows VMs] ***\nTASK [Join] ***\nfatal: [WS01]: UNREACHABLE! => {\"msg\": \"timed out\", \"unreachable\": true}\n" + recap,
			"Setting up the domain", `DC01, at "Promote it": The password does not meet the rules`},
		{"a command says why in its errors",
			"PLAY [Run user-defined roles] ***\nTASK [desk : Install it] ***\nfailed: [WS01] (item=a) => {\"msg\": \"non-zero return code\", \"stderr\": \"reading\\nE: no space left\\n\"}\n",
			"Setting up the lab on the VMs", `WS01, at "desk : Install it": non-zero return code E: no space left`},
		{"an answer that is no JSON", "PLAY [Setup VLANs] ***\nfatal: [router]: FAILED! => oh no\n", "Setting up the network", "router: oh no"},
		{"Ansible itself", "PLAY [Pre run checks] ***\nERROR! the role 'desk' was not found\n", "Setting up the network", "the role 'desk' was not found"},
		{"nothing said", "PLAY [Deploy DC VMs] ***\n", "Making the VMs", ""},
	} {
		at, why := whyFailed(all, tc.log)
		p := progress(db.Range{State: "failed", Steps: all, Step: int32(at)}, 0)
		if p == nil || p.Says != tc.step || why != tc.why {
			t.Errorf("%s: %+v, %q", tc.name, p, why)
		}
	}
	if _, why := whyFailed(all, "fatal: [DC01]: FAILED! => {\"msg\": \""+strings.Repeat("ä", 5000)+"\"}\n"); len([]rune(why)) > 320 {
		t.Errorf("a why of %d characters", len([]rune(why)))
	}
}
