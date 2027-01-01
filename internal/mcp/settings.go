package mcp

import (
	"encoding/json"

	"github.com/Bochlab/guildhall/internal/api"
)

// The tools of an Admin's key for Guildhall's settings.

const aboutSettings = "Tools for the settings of a Guildhall server, a cyber range learning platform, which your person administers. " +
	"Call read_settings first. Ask your person before you change one: it counts for everybody on the server at once."

type showWatchers struct {
	Shown string `json:"shown" enum:"yes,no" about:"yes: participants are shown who watches their screen, which is how Guildhall starts; no: only who takes control or connects"`
}

var settingsTools = []tool{
	newTool("read_settings", "Read the settings", reads, "The limits on Ranges, how releases are approved, and whether participants of a Simulation are shown who watches their screen.",
		func(ask Ask, in from) (string, error) {
			var out api.Settings
			if err := read(ask, "/api/settings", &out); err != nil {
				return "", err
			}
			b, err := json.MarshalIndent(out, "", "  ")
			return piece(string(b), in.From), err
		}),
	newTool("show_watchers", "Show participants who watches, or not", adds, "Whether the participants of every Simulation are shown who watches their screen. Whoever takes control or connects is always shown, and the briefing always says that staff may watch.",
		func(ask Ask, in showWatchers) (string, error) {
			err := post(ask, "/api/settings/watchers", api.WatchersRequest{Shown: in.Shown == "yes"}, nil)
			if in.Shown == "yes" {
				return "Participants are shown who watches their screen.", err
			}
			return "Participants are no longer shown who only watches their screen.", err
		}),
}
