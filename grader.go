// Package guildhall embeds Guildhall's own grader role, which it adds to the Ranges of Courses. The starter content is not in
// the program: starter/ is a repository of its own to publish, link or upload.
package guildhall

import "embed"

//go:embed ansible/roles/guildhall_grader
var Role embed.FS
