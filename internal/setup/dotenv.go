package setup

import (
	"regexp"
	"strings"

	"github.com/MicahParks/emailauthn/internal/config"
)

var (
	assignment  = regexp.MustCompile(`^(#)?(?:export )?([A-Z][A-Z0-9_]*)=(.*)$`)
	plainDotenv = regexp.MustCompile("^[^\\s#$'\"\\\\`]+$")
)

func parseDotenv(text string) (values map[string]string, order []string) {
	values = map[string]string{}
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		match := assignment.FindStringSubmatch(line)
		if match == nil || match[1] != "" {
			continue
		}
		name := match[2]
		if _, seen := values[name]; !seen {
			order = append(order, name)
		}
		values[name] = unquoteDotenv(match[3])
	}
	return values, order
}

func unquoteDotenv(raw string) string {
	raw = strings.TrimSpace(raw)
	switch {
	case strings.HasPrefix(raw, "'"):
		if end := strings.Index(raw[1:], "'"); end >= 0 {
			return raw[1 : 1+end]
		}
		return raw[1:]
	case strings.HasPrefix(raw, `"`):
		var b strings.Builder
		for i := 1; i < len(raw); i++ {
			switch c := raw[i]; {
			case c == '"':
				return b.String()
			case c == '\\' && i+1 < len(raw):
				i++
				if raw[i] == 'n' {
					b.WriteByte('\n')
				} else {
					b.WriteByte(raw[i])
				}
			default:
				b.WriteByte(c)
			}
		}
		return b.String()
	}
	if comment := strings.Index(raw, " #"); comment >= 0 {
		raw = raw[:comment]
	}
	return strings.TrimSpace(raw)
}

func quoteDotenv(value string) string {
	switch {
	case value == "" || plainDotenv.MatchString(value):
		return value
	case !strings.Contains(value, "'"):
		return "'" + value + "'"
	}
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, `$`, `\$`, "`", "\\`").Replace(value) + `"`
}

type entry struct {
	name  string
	value string
	note  string
}

type envStyle struct {
	header string
	raw    bool
}

func baseName(name string) string {
	return strings.TrimSuffix(name, config.FileSuffix)
}

func joins(section Section) bool {
	return section == SectionSystemEmail || section == SectionLicense
}

func renderEnv(template string, entries []entry, style envStyle) string {
	settings := settingsByName()
	value := map[string]string{}
	for _, e := range entries {
		value[e.name] = e.value
	}
	format := func(e entry) string {
		if style.raw {
			return e.name + "=" + e.value
		}
		return e.name + "=" + quoteDotenv(e.value)
	}
	written := map[string]bool{}
	var out []string
	if style.header != "" {
		out = append(out, wrapComment(style.header))
	}
	for paragraph := range strings.SplitSeq(strings.TrimSpace(template), "\n\n") {
		if paragraph == "" {
			continue
		}
		var comments, lines []string
		sections := map[Section]bool{}
		named := false
		for line := range strings.SplitSeq(paragraph, "\n") {
			match := assignment.FindStringSubmatch(line)
			if match == nil {
				comments = append(comments, line)
				continue
			}
			named = true
			name := match[2]
			sections[settings[baseName(name)].Section] = true
			if v, set := value[name]; set && !written[name] {
				lines = append(lines, format(entry{name: name, value: v}))
				written[name] = true
			}
		}
		if !named {
			if style.header == "" {
				out = append(out, paragraph)
			}
			continue
		}
		for _, e := range entries {
			if section := settings[baseName(e.name)].Section; !written[e.name] && joins(section) && sections[section] {
				lines = append(lines, format(e))
				written[e.name] = true
			}
		}
		if len(lines) > 0 {
			out = append(out, strings.Join(append(comments, lines...), "\n"))
		}
	}
	for _, e := range entries {
		if written[e.name] {
			continue
		}
		written[e.name] = true
		line := format(e)
		note := e.note
		if note == "" {
			note = settings[baseName(e.name)].Meaning
		}
		if note != "" {
			line = wrapComment(note) + "\n" + line
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n\n") + "\n"
}

func wrapComment(text string) string {
	const width = 78
	var lines []string
	line := "#"
	for word := range strings.FieldsSeq(text) {
		if len(line)+1+len(word) > width && line != "#" {
			lines = append(lines, line)
			line = "#"
		}
		line += " " + word
	}
	return strings.Join(append(lines, line), "\n")
}
