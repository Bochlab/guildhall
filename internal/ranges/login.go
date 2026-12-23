package ranges

import "strings"

// RDP is a .rdp file for the Workstation at host, made from template: its address, the username, and clipboard on, but
// never the password. It reaches the Workstation only over WireGuard.
func RDP(host, template string) []byte {
	user, _ := credentials(template)
	return []byte("full address:s:" + host + "\r\nusername:s:" + user + "\r\nredirectclipboard:i:1\r\n")
}

// credentials returns the generic login a Ludus template ships with ("Default Machine Credentials", docs.ludus.cloud
// quick-start/deploy-range).
// shortcut: keyed on the template name; carry the login in the Workstation definition if a Blueprint ever needs another.
func credentials(template string) (user, password string) {
	switch {
	case strings.HasPrefix(template, "kali"):
		return "kali", "kali"
	case strings.HasPrefix(template, "debian"):
		return "debian", "debian"
	}
	return "localuser", "password"
}
