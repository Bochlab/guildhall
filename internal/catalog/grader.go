package catalog

import (
	"fmt"
	"io/fs"
	"testing/fstest"
)

// GraderRole is Guildhall's own role that puts a Range Unit's seeded flags on the VMs its Checks name. Guildhall
// installs it from its own binary, never from a project, and adds it to Ranges itself.
const GraderRole = "guildhall_grader"

// Role is a role as Guildhall installs it: Version is the start of Digest, the digest of its files.
type Role struct {
	Name, Version, Digest string
	Archive               []byte // the tar Ludus installs
}

// Grader reads the grader role from the files in the binary.
func Grader(seedFS fs.FS) (Role, error) {
	dir := "ansible/roles/" + GraderRole
	files := fstest.MapFS{}
	err := fs.WalkDir(seedFS, dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(seedFS, p)
		files[p] = &fstest.MapFile{Data: b}
		return err
	})
	if err != nil {
		return Role{}, fmt.Errorf("the grader role: %w", err)
	}
	name, sum, err := seedRole(files, dir)
	if err != nil {
		return Role{}, fmt.Errorf("the grader role: %w", err)
	}
	archive, err := roleTar(files, dir, name)
	return Role{Name: name, Version: sum[:12], Digest: sum, Archive: archive}, err
}
