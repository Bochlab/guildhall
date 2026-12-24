package catalog

import (
	"archive/zip"
	"context"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sync"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/source"
)

// FolderBuild builds the package of the Course folder dir as a release of it is built, with configs, range configs by
// name, as the published Range designs.
func FolderBuild(dir string, configs map[string][]byte) (Package, []api.CourseUnit, error) {
	vms := map[string][]api.VM{}
	for slug, c := range configs {
		var err error
		if vms[slug], err = checkVMs(string(c)); err != nil {
			return Package{}, nil, err
		}
	}
	slug, files := filepath.Base(dir), source.Files{}
	disk := os.DirFS(dir)
	err := fs.WalkDir(disk, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		files[path.Join("courses", slug, p)], err = fs.ReadFile(disk, p)
		return err
	})
	if err != nil {
		return Package{}, nil, err
	}
	co, p, err := buildCourse(files, slug, vms)
	return p, co.Units, err
}

func FolderPackage(dir string, configs map[string][]byte) (Package, error) {
	p, _, err := FolderBuild(dir, configs)
	return p, err
}

// CheckArchive is readArchive's verdict on an imported ZIP.
func CheckArchive(raw []byte) error {
	_, err := readArchive(raw)
	return err
}

func NewEntryReader(ctx context.Context, f *zip.File) io.ReadSeekCloser {
	return &entryReader{ctx: ctx, f: f, skips: new(sync.Mutex)}
}
