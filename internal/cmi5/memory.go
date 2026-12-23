package cmi5

import (
	"context"
	"slices"
	"time"
)

// Memory is the Records of one registration kept in memory: a staff Preview's.
type Memory struct {
	Statements []Statement
	docs       map[Key]Document
}

func (m *Memory) Statement(_ context.Context, id string) ([]byte, error) {
	i := slices.IndexFunc(m.Statements, func(s Statement) bool { return s.ID == id })
	if i < 0 {
		return nil, nil
	}
	return m.Statements[i].Body, nil
}

func (m *Memory) Append(_ context.Context, s Statement) error {
	m.Statements = append(m.Statements, s)
	return nil
}

func (m *Memory) Document(_ context.Context, k Key) (*Document, error) {
	d, ok := m.docs[k]
	if !ok {
		return nil, nil
	}
	return &d, nil
}

func (m *Memory) PutDocument(_ context.Context, k Key, d *Document) error {
	if m.docs == nil {
		m.docs = map[Key]Document{}
	}
	if d == nil {
		delete(m.docs, k)
	} else {
		m.docs[k] = *d
	}
	return nil
}

func (m *Memory) Documents(_ context.Context, k Key, since time.Time) ([]string, error) {
	var ids []string
	for o, d := range m.docs {
		id := o.ID
		if o.ID = k.ID; o == k && d.Updated.After(since) {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids, nil
}
