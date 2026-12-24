// Package guildhall holds the starter content in the program, so an install without internet access or a checkout has
// it. It is here because Go embeds only what lies below the file that asks.
package guildhall

import "embed"

// Starter is what the Forge imports of starter/.
//
//go:embed starter/ansible starter/blueprints starter/courses
var Starter embed.FS
