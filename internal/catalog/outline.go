package catalog

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"

	"github.com/Bochlab/guildhall/internal/api"
)

// composedOutline reads the outline of a frozen effective package from its cmi5.xml: each block and AU in document order with its nesting, title as text, and for an AU what the manifest binds to it.
func composedOutline(z []byte, m Manifest) ([]api.OutlineItem, error) {
	zr, err := zip.NewReader(bytes.NewReader(z), int64(len(z)))
	if err != nil {
		return nil, err
	}
	var raw []byte
	for _, f := range zr.File {
		if f.Name != "cmi5.xml" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		raw, err = io.ReadAll(io.LimitReader(rc, maxPackageXML+1))
		rc.Close()
		if err != nil {
			return nil, err
		}
	}
	if raw == nil {
		return nil, fmt.Errorf("the frozen package has no cmi5.xml")
	}
	root, err := parseCmi5(raw)
	if err != nil {
		return nil, err
	}
	byID := map[string]PackageAU{}
	for _, au := range m.AUs {
		byID[au.ID] = au
	}
	out := []api.OutlineItem{}
	var walk func(n *xnode, depth int)
	walk = func(n *xnode, depth int) {
		for _, k := range n.kids {
			if !k.cmi("block") && !k.cmi("au") {
				continue
			}
			it := api.OutlineItem{Depth: depth, Kind: "block"}
			it.ID, _ = k.attr("id")
			for _, t := range k.kids {
				if t.cmi("title") {
					it.Title = firstLang(t)
				}
			}
			if k.cmi("block") {
				out = append(out, it)
				walk(k, depth+1)
				continue
			}
			au, ok := byID[it.ID]
			if !ok {
				continue // never: the manifest binds every AU of the package it was built with
			}
			i := au.Index
			it.Kind, it.AU, it.MoveOn, it.EffectiveMoveOn, it.MasteryScore = au.Kind, &i, au.MoveOn, au.EffectiveMoveOn, au.MasteryScore
			out = append(out, it)
		}
	}
	walk(root, 0)
	return out, nil
}
