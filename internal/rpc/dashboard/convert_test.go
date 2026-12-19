package dashboard

import (
	"fmt"
	"strings"
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"

	adminv1 "github.com/MicahParks/emailauthn/gen/emailauthn/admin/v1"
	dashboardv1 "github.com/MicahParks/emailauthn/gen/emailauthn/dashboard/v1"
)

func compatible(from, to protoreflect.MessageDescriptor, path string, seen map[string]bool) []string {
	key := string(from.FullName()) + ">" + string(to.FullName())
	if seen[key] {
		return nil
	}
	seen[key] = true
	var problems []string
	fields := from.Fields()
	for i := range fields.Len() {
		f := fields.Get(i)
		name := path + string(f.Name())
		g := to.Fields().ByNumber(f.Number())
		switch {
		case g == nil:
			problems = append(problems, name+": dropped")
		case f.Kind() != g.Kind() || f.Cardinality() != g.Cardinality() || f.IsMap() != g.IsMap():
			problems = append(problems, fmt.Sprintf("%s: %s %s becomes %s %s", name, f.Cardinality(), f.Kind(), g.Cardinality(), g.Kind()))
		case f.Kind() == protoreflect.EnumKind:
			problems = append(problems, enumCompatible(f.Enum(), g.Enum(), name)...)
		case f.Kind() == protoreflect.MessageKind || f.Kind() == protoreflect.GroupKind:
			problems = append(problems, compatible(f.Message(), g.Message(), name+".", seen)...)
		}
	}
	return problems
}

func enumCompatible(from, to protoreflect.EnumDescriptor, path string) []string {
	var problems []string
	fromPrefix, toPrefix := enumPrefix(from), enumPrefix(to)
	values := from.Values()
	for i := range values.Len() {
		v := values.Get(i)
		w := to.Values().ByNumber(v.Number())
		if w == nil || strings.TrimPrefix(string(v.Name()), fromPrefix) != strings.TrimPrefix(string(w.Name()), toPrefix) {
			problems = append(problems, fmt.Sprintf("%s: %s has no twin", path, v.Name()))
		}
	}
	return problems
}

func enumPrefix(e protoreflect.EnumDescriptor) string {
	first := string(e.Values().Get(0).Name())
	return strings.TrimSuffix(first, "UNSPECIFIED")
}

func TestSystemEmailMessageConverts(t *testing.T) {
	if problems := compatible((&adminv1.EmailMessage{}).ProtoReflect().Descriptor(), (&dashboardv1.EmailMessage{}).ProtoReflect().Descriptor(), "", map[string]bool{}); len(problems) > 0 {
		t.Fatalf("admin.v1 EmailMessage does not convert to dashboard.v1's:\n%s", strings.Join(problems, "\n"))
	}
}
