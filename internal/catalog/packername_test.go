package catalog

import (
	"strings"
	"testing"
)

// The template name is read from the parsed packer file whatever the layout, and only from forms whose name Guildhall
// knows without evaluating.
func TestPackerName(t *testing.T) {
	const def = "variable \"vm_name\" {\n  type    = string\n  default = \"box-x64-template\"\n}\n"
	for _, c := range []struct{ hcl, name, refused string }{
		{def + "source \"proxmox-iso\" \"vm\" {\n  vm_name = var.vm_name\n}\n", "box-x64-template", ""},
		{def + "source \"proxmox-iso\" \"vm\" {\n  vm_name = var.vm_name # the standard name\n}\n", "box-x64-template", ""},
		{def + "source \"proxmox-iso\" \"vm\" { vm_name = \"${var.vm_name}\" }\n", "box-x64-template", ""},
		{def + "source \"proxmox-iso\" \"vm\" {\n  // vm_name = \"other\"\n}\n", "box-x64-template", ""},
		{"source \"proxmox-iso\" \"vm\" { vm_name = \"plain-x64-template\" }\n", "plain-x64-template", ""},
		{def + "source \"proxmox-iso\" \"vm\" { vm_name = \"${var.vm_name}-updated\" }\n", "box-x64-template", "vm_name = \"${var.vm_name}-updated\""},
		{def + "locals {\n  n = \"x\"\n}\nsource \"proxmox-iso\" \"vm\" {\n  vm_name = local.n\n}\n", "box-x64-template", "vm_name = local.n"},
		{def + "source \"proxmox-iso\" \"vm\" {\n  vm_name = lower(var.vm_name)\n}\n", "box-x64-template", "lower(var.vm_name)"},
		{"variable \"vm_name\" {\n  default = \"${var.x}\"\n}\nsource \"proxmox-iso\" \"vm\" {\n  vm_name = var.vm_name\n}\n", "", "vm_name = var.vm_name"},
		{"variable \"vm_name\" {\n  default = upper(\"x\")\n}\n", "", "cannot read the template's name"},
		{def + def, "", "more than once"},
		{"source \"proxmox-iso\" \"vm\" {\n", "", "not valid HCL"},
	} {
		name, err := packerName([]byte(c.hcl))
		if name != c.name || (c.refused == "") != (err == nil) || err != nil && !strings.Contains(err.Error(), c.refused) {
			t.Errorf("%q: got %q, %v; want %q, refused for %q", c.hcl, name, err, c.name, c.refused)
		}
	}
}
