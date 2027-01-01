// Package guildhall holds the starter content in the program, so an install without internet access or a checkout has
// it. It is here because Go embeds only what lies below the file that asks.
package guildhall

import "embed"

// Starter is what the Forge imports of starter/.
//
//go:embed starter/ansible starter/blueprints starter/courses
var Starter embed.FS

// Skills are how an AI agent, or a person, writes good content: a folder each, with its SKILL.md. An agent without a
// checkout reads the same files over MCP.
//
//go:embed starter/.agents/skills
var Skills embed.FS

// Examples are the teams an Owner can add to an empty Organization, a file each. They are no content of the Forge.
//
//go:embed starter/organizations/*.yml
var Examples embed.FS
