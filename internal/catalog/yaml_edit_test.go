package catalog

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/Bochlab/guildhall/internal/api"
)

// The Forge's forms write YAML with another reader than the server's. What they made of the starter files in
// web/src/sites/forge/edit/yaml.test.ts must say the same here.
func TestTheServerReadsWhatTheFormsWrote(t *testing.T) {
	b, err := os.ReadFile("../../web/src/sites/forge/edit/yaml.made.json")
	if err != nil {
		t.Fatal(err)
	}
	var made []struct {
		YAML string
		Says any
	}
	if err := json.Unmarshal(b, &made); err != nil || len(made) < 20 {
		t.Fatalf("%d files: %v", len(made), err)
	}
	for _, m := range made {
		var v, says any
		if err := yaml.Unmarshal([]byte(m.YAML), &v); err != nil {
			t.Errorf("%v in\n%s", err, m.YAML)
			continue
		}
		b, _ := json.Marshal(v)
		if json.Unmarshal(b, &says); !reflect.DeepEqual(says, m.Says) {
			t.Errorf("read as\n%s\nfrom\n%s", b, m.YAML)
		}
	}
}

// A form shows a value only as the server reads it, and says so where the two spell it differently: each field of every
// form, in the types that a release is graded and a Range is launched by.
func TestAFormShowsWhatTheServerReads(t *testing.T) {
	b, err := os.ReadFile("../../web/src/sites/forge/edit/fields.made.json")
	if err != nil {
		t.Fatal(err)
	}
	var made []struct {
		YAML   string
		Design bool
		Fields map[string]any
	}
	if err := json.Unmarshal(b, &made); err != nil || len(made) < 50 {
		t.Fatalf("%d files: %v", len(made), err)
	}
	seen := 0
	for _, m := range made {
		var course struct {
			Title, Description, Style string
			Objectives                []*string // yaml.v3 leaves an empty one out of a []string, and the next takes its place
			Units                     []api.CourseUnit
		}
		var config rangeConfig
		var v any = &course
		if m.Design {
			v = &config
		}
		if err := yaml.Unmarshal([]byte(m.YAML), v); err != nil && !errors.As(err, new(*yaml.TypeError)) {
			t.Fatalf("%v in\n%s", err, m.YAML)
		}
		reads := map[string]any{}
		fields(reflect.ValueOf(v).Elem(), "", reads)
		gaps := map[string]bool{} // the lists of texts with an empty one, which yaml.v3 leaves out as well
		for at, shown := range m.Fields {
			if m := textList.FindString(at); m != "" && shown == nil {
				gaps[m] = true
			}
		}
		for at, shown := range m.Fields {
			seen++
			if gaps[textList.FindString(at)] {
				continue
			}
			if got := reads[at]; shown != "?" && got != shown && !(empty(got) && empty(shown)) {
				t.Errorf("%s: the server reads %v and the form %v in\n%s", at, got, shown, m.YAML)
			}
		}
	}
	if seen < 1000 {
		t.Fatalf("only %d fields", seen)
	}
}

// textList is the list of texts a field is in.
var textList = regexp.MustCompile(`^.*/(hints|answers|orders)/`)

// empty is what a field reads as when nothing is written there.
func empty(v any) bool { return v == nil || reflect.ValueOf(v).IsZero() }

// fields adds each text, number and yes or no in v to out, by its path in YAML.
func fields(v reflect.Value, at string, out map[string]any) {
	switch v.Kind() {
	case reflect.Struct:
		for i := range v.NumField() {
			f := v.Type().Field(i)
			name, _, _ := strings.Cut(f.Tag.Get("yaml"), ",")
			fields(v.Field(i), at+cmp.Or(name, strings.ToLower(f.Name))+"/", out)
		}
	case reflect.Slice:
		for i := range v.Len() {
			fields(v.Index(i), fmt.Sprintf("%s%d/", at, i), out)
		}
	case reflect.Interface: // a number or a word
		if !v.IsNil() {
			out[strings.TrimSuffix(at, "/")] = fmt.Sprint(v.Interface())
		}
	case reflect.Pointer:
		if !v.IsNil() {
			fields(v.Elem(), at, out)
		}
	default:
		if v.CanInt() {
			v = reflect.ValueOf(float64(v.Int()))
		}
		out[strings.TrimSuffix(at, "/")] = v.Interface()
	}
}

// The map beside the form is drawn in the browser, from its own reading of the range config (describe in Design.tsx).
func TestTheMapOfTheFormsIsTheServersOwn(t *testing.T) {
	b, err := os.ReadFile("../../web/src/sites/forge/edit/map.made.json")
	if err != nil {
		t.Fatal(err)
	}
	var made []struct {
		YAML    string
		VMs     []api.VM
		Network api.Network
	}
	if err := json.Unmarshal(b, &made); err != nil || len(made) < 3 {
		t.Fatalf("%d designs: %v", len(made), err)
	}
	for _, m := range made {
		vms, network, err := Network(m.YAML, &api.Workstation{VM: "{{ range_id }}-a"})
		if err != nil {
			t.Fatal(err)
		}
		for i := range vms {
			vms[i].Controls = "" // for the grader alone: no API answer carries it
		}
		if !reflect.DeepEqual(vms, m.VMs) || !reflect.DeepEqual(network, m.Network) {
			t.Errorf("the server reads\n%+v\n%+v\nand the form\n%+v\n%+v", vms, network, m.VMs, m.Network)
		}
	}
}
