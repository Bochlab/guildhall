package catalog

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

// A diagram is a fenced block of a page with the language "diagram": boxes and the lines between them, as text. The
// browser draws it (web/src/shared/Diagram.tsx), which reads the same words; testdata/diagrams.json holds both to them.

const (
	maxBoxes     = 30
	maxLinks     = 60
	maxBoxText   = 40
	maxDiagramAs = 300
)

var (
	diagramFence = regexp.MustCompile("(?ms)^[ \t]*(?:```+|~~~+)[ \t]*diagram[ \t]*\r?\n(.*?)(?:^[ \t]*(?:```|~~~)|\\z)")
	diagramArrow = regexp.MustCompile(`[ \t]+(?:->|--)[ \t]+`)
	diagramBox   = regexp.MustCompile(`^([^():]+?)(?:[ \t]*\(([^()]+)\))?$`)
)

// checkDiagrams checks each diagram of a Markdown text.
func checkDiagrams(md []byte) error {
	for i, m := range diagramFence.FindAllSubmatch(md, -1) {
		if err := checkDiagram(string(m[1])); err != nil {
			return fmt.Errorf("diagram %d: %w", i+1, err)
		}
	}
	return nil
}

func checkDiagram(text string) error {
	boxes, links, alt := map[string]bool{}, 0, false
	short := func(s string) bool { return utf8.RuneCountInString(s) <= maxBoxText }
	for i, line := range strings.Split(text, "\n") {
		bad := func(format string, a ...any) error {
			return fmt.Errorf("line %d: "+format, append([]any{i + 1}, a...)...)
		}
		if line = strings.TrimSpace(line); line == "" {
			continue
		}
		if !alt {
			says, ok := strings.CutPrefix(line, "alt:")
			if says = strings.TrimSpace(says); !ok || says == "" || utf8.RuneCountInString(says) > maxDiagramAs {
				return bad("a diagram starts with alt: and what it shows, in at most %d characters", maxDiagramAs)
			}
			alt = true
			continue
		}
		way, label, labelled := strings.Cut(line, ": ")
		names := diagramArrow.Split(" "+way+" ", -1) // an arrow at an end leaves an empty box
		if label = strings.TrimSpace(label); labelled && (label == "" || !short(label) || len(names) < 2) {
			return bad("after the colon stands what a line between two boxes says, in at most %d characters", maxBoxText)
		}
		was := ""
		for j, n := range names {
			m := diagramBox.FindStringSubmatch(strings.TrimSpace(n))
			if m == nil || !short(m[1]) || !short(m[2]) {
				return bad("%q is not a box: write its name, and in parentheses what stands under it, each in at most %d characters, with -> or -- between two boxes", strings.TrimSpace(n), maxBoxText)
			}
			if j > 0 && m[1] == was {
				return bad("a line from %q to itself", was)
			}
			was, boxes[m[1]] = m[1], true
		}
		links += len(names) - 1
	}
	switch {
	case !alt || len(boxes) == 0:
		return fmt.Errorf("it needs a first line such as alt: The learner reaches the server, and below it at least one box")
	case len(boxes) > maxBoxes || links > maxLinks:
		return fmt.Errorf("it has %d boxes and %d lines, more than %d and %d; make two smaller ones", len(boxes), links, maxBoxes, maxLinks)
	}
	return nil
}
