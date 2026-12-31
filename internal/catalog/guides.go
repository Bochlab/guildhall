package catalog

import (
	"reflect"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/Bochlab/guildhall"
	"github.com/Bochlab/guildhall/internal/api"
)

// The bundled walkthrough applies only to the Check it was written for. Authors
// can reuse a slug and a key with a completely different task in a later version.
func guideItems(slug string, us []api.CourseUnit) []api.GuideItem {
	var starter struct{ Units []api.CourseUnit }
	if _, ok := walkthroughs[slug]; ok {
		if b, err := guildhall.Starter.ReadFile("starter/courses/" + slug + "/course.yml"); err == nil {
			if yaml.Unmarshal(b, &starter) != nil {
				starter.Units = nil
			}
		}
	}
	out := []api.GuideItem{}
	for _, u := range us {
		entry := func(key, prompt string) api.GuideItem {
			return api.GuideItem{Unit: u.Key, Title: u.Title, Key: key, Prompt: prompt, Hints: []string{}}
		}
		for _, k := range u.Checks {
			i := entry(k.Key, k.Description)
			i.Hints = append(i.Hints, k.Hints...)
			for _, original := range starter.Units {
				if original.Key != u.Key || original.Blueprint != u.Blueprint {
					continue
				}
				for _, check := range original.Checks {
					if check.Expect == "" && k.Expect == "match" {
						check.Expect = "match"
					}
					if reflect.DeepEqual(check, k) {
						w := walkthroughs[slug][k.Key]
						i.Ask, i.Solution, i.Verify = w.ask, w.steps, w.verify
						if len(i.Hints) > 1 {
							i.Hints = i.Hints[:len(i.Hints)-1]
						}
					}
				}
			}
			out = append(out, i)
		}
		for _, q := range u.Questions {
			i := entry(q.Key, q.Prompt)
			i.Ask = "Which part of the question rules out your next best answer?"
			i.Verify = "Ask the learner to explain the choice in their own words before retrying."
			switch q.Kind {
			case "fill_in":
				i.Ask = "What term or command does the question ask for?"
				i.Solution = strings.Join(q.Answers, " or ")
				i.Verify = "Compare the spelling with an accepted answer. Case and extra spaces do not matter."
			case "ordering":
				i.Ask = "Which step has to happen first? What depends on it?"
				names := map[string]string{}
				first := []string{}
				for _, ch := range q.Choices {
					names[ch.Key] = ch.Text
					first = append(first, ch.Text)
				}
				i.Solution = strings.Join(first, " → ")
				for _, order := range q.Orders {
					alt := []string{}
					for key := range strings.SplitSeq(order, ",") {
						alt = append(alt, names[strings.TrimSpace(key)])
					}
					i.Solution += "\nAlso accepted: " + strings.Join(alt, " → ")
				}
				i.Verify = "Read the steps back in sequence and check each prerequisite."
			default:
				var feedback []string
				for _, ch := range q.Choices {
					if ch.Key == q.Answer {
						i.Solution = ch.Text
						if ch.Feedback != "" {
							i.Verify = ch.Feedback
						}
					} else if ch.Feedback != "" {
						feedback = append(feedback, "If they chose “"+ch.Text+"” - "+ch.Feedback)
					}
				}
				if i.Solution != "" && len(feedback) > 0 {
					i.Solution += "\n\n" + strings.Join(feedback, "\n")
				}
			}
			if q.Feedback != "" {
				i.Verify = q.Feedback
			}
			out = append(out, i)
		}
		for _, card := range u.Cards {
			i := entry(card.Key, card.Front)
			i.Ask = "Can you recall the answer without turning the card over?"
			i.Solution = card.Back
			i.Verify = "Ask for an example, then revisit the card at the end of the unit."
			out = append(out, i)
		}
	}
	return out
}

type walkthrough struct{ ask, steps, verify string }

var walkthroughs = map[string]map[string]walkthrough{
	"network-basics": {
		"gateway":   {"Which computer is this terminal controlling?", "1. On Kali, use exit to leave any SSH session.\n2. Run ip route show default and read the address after via on the first default route.\n3. Replace ADDRESS with that IP in echo ADDRESS > /home/kali/gateway.txt", "Run cat /home/kali/gateway.txt on Kali. Only the IP belongs there. If there is no default route, check lab readiness."},
		"name":      {"Which address does DNS return to the desktop?", "On Kali run dig +short files.guild.test. Copy the IPv4 address alone into /home/kali/files.txt.", "Compare cat /home/kali/files.txt with the answer from DNS. Do not use the gateway address."},
		"intranet":  {"Can the server itself open the site?", "From Kali connect with ssh ops@web.guild.test. Check the listener with ss -ltn. Set LISTEN=0.0.0.0 in /etc/intranet.conf using sudo nano. Run sudo systemctl restart intranet and exit.", "On Kali open http://web.guild.test:8080/. If it fails, check that the service restarted and listens beyond loopback."},
		"file-site": {"Is the site listening but unreachable from Kali?", "Connect to files.guild.test as ops. Confirm port 8000 with ss -ltn. Check sudo ufw status and add the missing rule with sudo ufw allow 8000/tcp. Return to Kali with exit.", "Open http://files.guild.test:8000/prices.txt on Kali and check the first line starts with Price."},
		"firewall":  {"What must still be protected after the site opens?", "On files.guild.test check sudo ufw status. Keep SSH allowed and the firewall active. Allow only the requested site port with sudo ufw allow 8000/tcp.", "Check for both active status and an ALLOW entry for 8000/tcp. A reachable site alone is insufficient."},
		"hosts":     {"Why might one server disagree with DNS?", "On web.guild.test compare dig +short files.guild.test with getent ahostsv4 files.guild.test. Use sudo nano /etc/hosts to remove only the stale entry for files.guild.test.", "Repeat both lookups on web. Their first IPv4 addresses should agree."},
		"old-port":  {"Which local listener is left after accounting for SSH and the file site?", "In the files server terminal list listeners with ss -ltn. Match the remaining lab port and run nc -w 3 localhost 47113. Enter only the reply in the Check.", "Use the current lab’s reply. Localhost must refer to files, not Kali."},
	},
	"linux-first-steps": {
		"codename":      {"Which part of the release information is the codename?", "In a Kali terminal run lsb_release -cs. Enter only the printed codename.", "Check for an extra label or version number."},
		"root-flag":     {"Which user owns the file?", "On the exercise desktop read the provided exercise file with sudo cat /root/flag.txt. Submit the displayed value.", "Compare with this Range’s copy and omit the terminal prompt."},
		"hello-file":    {"Does printing text also save it?", "On Kali run echo hello > /tmp/guildhall.txt.", "Run cat /tmp/guildhall.txt and check for a single lowercase hello."},
		"read-the-flag": {"What action does the audit log record?", "Read the exercise file on Kali with sudo cat /root/flag.txt, then submit from that same Range.", "Confirm the read occurred after launch. Typing an answer by itself creates no read event."},
	},
	"linux-basics": {
		"errors":       {"Which account owns the output file?", "As ops on the server run grep ERROR /srv/logs/orders.log > ~/errors.txt.", "Compare the complete matching lines in order. Repeating with >> duplicates them."},
		"robin":        {"Is editors a group or an account?", "Create robin with sudo adduser robin if missing. Run sudo usermod -aG editors robin.", "Check id -nG robin for editors. Preserve existing group memberships."},
		"folder":       {"Who needs to traverse this folder?", "Run sudo chgrp editors /srv/reports followed by sudo chmod 2770 /srv/reports.", "Inspect ls -ld /srv/reports. The group needs read, write and traversal. Others need none."},
		"indexer":      {"What is different about stopping and disabling?", "On the lab server run sudo systemctl disable --now indexer.", "Check systemctl is-active indexer and systemctl is-enabled indexer. Expect inactive and disabled."},
		"support-code": {"Where does the service record its startup messages?", "Run sudo journalctl -u reports -n 20 on the server. Read the support message and enter only the current code.", "Verify the unit name and timestamp. A code from a different Range will not work."},
		"site":         {"Which folder should the service serve?", "Edit /etc/reports/reports.conf with sudo nano. Set FOLDER=/srv/reports, save and run sudo systemctl restart reports.", "On the server curl http://127.0.0.1:8080/july.txt should return a line beginning July."},
		"space":        {"Which large file is temporary and which is the database?", "Inspect sizes under /var/lib/office with sudo du -ah /var/lib/office. Identify the temporary export by name and size. Remove only that export after checking its full path.", "Verify orders.db remains nonempty and no temporary file larger than 500 MB remains."},
		"tool":         {"Which package supplies the requested command?", "On the server run sudo apt update and then sudo apt install tree.", "Check command -v tree. If installation failed, review package access before retrying."},
	},
	"active-directory-basics": {
		"robin":  {"Where in the directory should the account live?", "In Active Directory Users and Computers expand Office. Create the Sales organizational unit there. Create robin.hale inside Sales, set a lab password and enable the account.", "Check Get-ADUser robin.hale for Enabled and the Sales then Office distinguished name."},
		"group":  {"Does creating an organizational unit grant membership?", "In Sales create a global security group named Sales. Open Members, add robin.hale and apply.", "Check Get-ADGroupMember Sales. The account must be listed directly."},
		"folder": {"Should access follow a user or the department?", "On the member server open the Security properties of C:\\Shares\\Sales. Add GUILD\\Sales with Modify applying to this folder, subfolders and files.", "Check the inherited file and folder permissions with icacls. Confirm the domain group was selected."},
		"mia":    {"Which three conditions will let Mia sign in safely?", "In the lab directory find mia.ito. Reset the password, require a change at next sign-in, and enable the account.", "Verify Enabled and pwdLastSet equal to zero for the change requirement. Do not store the password in notes."},
		"admins": {"Who was temporarily added to the group?", "Inspect the Domain Admins membership in the lab. Remove only temp.contractor from the group, keeping the user account.", "Confirm Administrator and domainadmin are the only remaining members."},
		"policy": {"How does the policy reach Office users?", "In Group Policy Management create and link a policy on Office. In User Configuration, Administrative Templates, Control Panel, Personalization, enable the screen saver timeout and set 600 seconds.", "Check the link is enabled on Office and the user setting is in seconds, not minutes."},
		"dns":    {"Which computer should the alias name?", "In DNS Manager open the guild.test forward zone. Create a CNAME named files pointing to the member server’s fully qualified computer name.", "Resolve files.guild.test and compare with the member server. Avoid pointing at the controller."},
	},
	"windows-server-basics": {
		"errors":       {"How do you keep only uppercase ERROR lines?", "In PowerShell on the lab server run Get-Content C:\\Office\\Logs\\orders.log | Where-Object { $_ -cmatch 'ERROR' } | Set-Content C:\\Office\\errors.txt", "Read the output file. Check case, order and that whole lines were retained."},
		"robin":        {"Is this a local or a domain account?", "In Computer Management create the local user robin with a lab password. Enable the account and add it to the local Editors group.", "Check Get-LocalGroupMember Editors and Get-LocalUser robin."},
		"folder":       {"Which permission allows changes without transferring control?", "Open Security on C:\\Shares\\Reports. Grant Editors Modify for the folder, subfolders and files.", "Inspect the inherited entries. Remove any accidental Full control grant for Editors."},
		"printing":     {"Does running now guarantee it starts after a reboot?", "Open Services, find Print Spooler, set startup to Automatic and start it.", "Check both Running and Automatic."},
		"indexer":      {"Is the old indexer a service or a scheduled task?", "Open Task Scheduler Library, then Office. End Search Indexer (old) and disable that task.", "Refresh the task list. Its status should be Disabled and it should no longer run."},
		"support-code": {"Which event source wrote the message?", "In Event Viewer open Windows Logs, Application. Filter by Office Copy. Read the latest message and enter just the reported code.", "Confirm the provider and the current exercise instance."},
		"port":         {"Which process owns the Reports listener?", "Find reports-site.ps1 in Get-CimInstance Win32_Process. Use its process ID for NUMBER in Get-NetTCPConnection -State Listen -OwningProcess NUMBER.", "Read LocalPort, not ProcessId. The bundled site listens on 8620."},
		"firewall":     {"Is the visitor initiating an inbound or outbound connection?", "On the lab server create an inbound Windows Firewall rule for TCP local port 8620. Choose Allow and name it Reports site.", "Check that this single-port rule is enabled and the firewall remains on."},
	},
	"sort-the-inbox": {
		"find-ledger":   {"Which part of the filename is known?", "In the exercise inbox use find /srv/inbox -name ledger.txt. Open the matching file and enter its contents.", "Keep the original file for the sorting step."},
		"find-handover": {"What does an ordinary directory listing hide?", "List /srv/inbox with ls -a. Read .handover and enter the exercise value.", "Check the leading dot and top-level folder."},
		"find-list":     {"How can a dash be mistaken for an option?", "Open the quoted full path '/srv/inbox/to sort/-guest list.txt'. Enter the exercise value.", "Check both spaces and the leading dash."},
		"sort-ledger":   {"Should the original move?", "On Kali run mkdir -p ~/sorted/finance then cp /srv/inbox/incoming/2024/spring/ledger.txt ~/sorted/finance/", "Compare the copy with the original using cmp."},
		"sort-people":   {"What names should the copies have?", "Run mkdir -p ~/sorted/people then copy /srv/inbox/.handover to ~/sorted/people/handover.txt and '/srv/inbox/to sort/-guest list.txt' to ~/sorted/people/guest-list.txt.", "List both destination files. The handover copy has no leading dot."},
		"keep-private":  {"Who owns finance?", "As kali run chmod 700 ~/sorted/finance.", "Use ls -ld ~/sorted/finance. Only kali should have access."},
		"pack":          {"Which directory should the archive start with?", "In /home/kali run tar -czf sorted.tar.gz sorted.", "Use tar -tzf sorted.tar.gz. All three files should be beneath sorted/."},
	},
	"ssh-tunnels": {
		"gate-key":  {"Which half of the key can be shared?", "On the lab desktop use an existing exercise key or create one without overwriting other keys. Install only its public part for ops on the exercise gateway.", "Confirm the gateway accepts the lab key. Keep the private key on the desktop."},
		"inner-key": {"Which user owns the destination account?", "Set up the inner alias from the next check first. Install the lab public key for the inner ops account using the Course’s key lesson.", "Test the inner alias from the desktop and check which account opened."},
		"names":     {"Which short name describes the intermediate host?", "In the desktop SSH configuration define gate for the exercise gateway. Define inner for inner.guild.test with User ops and ProxyJump gate.", "Inspect the resolved configuration for inner. Check the destination name, user and gateway."},
		"code":      {"Which machine owns the handover file?", "Open the exercise inner session as ops. Read handover/code.txt in that account’s home and enter only its contents.", "Confirm the terminal is on inner and the value comes from this lab."},
		"master":    {"How long must a shared session persist?", "Apply the sharing lesson to gate with automatic sharing, a unique control socket and a 30 minute persistence interval. Open the gate session again.", "Verify the master is still open after leaving the session. Check time units."},
		"local":     {"Where should the browser connect?", "In the local forwarding exercise use desktop loopback port 8080 as the listener and the inner server’s loopback port 8080 as the destination. Leave the exercise session open.", "Open the desktop loopback URL on port 8080 and confirm the inner status page."},
		"remote":    {"Which machine serves hello.txt?", "Create hello.txt containing hello on the desktop. Start the lesson’s loopback web server on 8000. In a second terminal follow the remote forwarding example with the gateway listener on loopback port 9000.", "Read /hello.txt from gateway loopback port 9000. Keep the desktop server running."},
		"dynamic":   {"Which side resolves the exercise wiki name?", "Use the lesson’s dynamic forwarding example for the lab gateway. Select the desktop loopback listener on 1080 in the exercise browser and use proxy DNS.", "Verify that the exercise wiki loads in that browser. Restore its settings after the exercise."},
	},
}
