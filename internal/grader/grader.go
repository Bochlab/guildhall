// Package grader embeds Guildhall's own grader role, which it adds to the Ranges of Courses.
package grader

import "embed"

//go:embed guildhall_grader
var Role embed.FS
