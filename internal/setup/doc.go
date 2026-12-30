package setup

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

type doc struct {
	path  string
	lines []string
}

func parseDoc(path, text string) *doc {
	return &doc{path: path, lines: strings.Split(strings.TrimRight(text, "\n"), "\n")}
}

func (d *doc) String() string {
	return strings.Join(d.lines, "\n") + "\n"
}

func indentOf(line string) int {
	return len(line) - len(strings.TrimLeft(line, " "))
}

func blank(line string) bool {
	return strings.TrimSpace(line) == ""
}

func (d *doc) end(start int) int {
	indent := indentOf(d.lines[start])
	end := len(d.lines)
	for i := start + 1; i < len(d.lines); i++ {
		if !blank(d.lines[i]) && indentOf(d.lines[i]) <= indent {
			end = i
			break
		}
	}
	for end-1 > start && blank(d.lines[end-1]) {
		end--
	}
	return end
}

func keyed(line, key string) bool {
	trimmed := strings.TrimSpace(line)
	return trimmed == key+":" || strings.HasPrefix(trimmed, key+": ")
}

func (d *doc) find(path ...string) (start, end int, err error) {
	from, to := 0, len(d.lines)
	for depth, key := range path {
		indent, found := -1, false
		for i := from; i < to; i++ {
			line := d.lines[i]
			if blank(line) || strings.HasPrefix(strings.TrimSpace(line), "#") {
				continue
			}
			if indent < 0 {
				indent = indentOf(line)
			}
			if indentOf(line) == indent && keyed(line, key) {
				start, end, found = i, d.end(i), true
				break
			}
		}
		if !found {
			return 0, 0, fmt.Errorf("%s: no %s", d.path, strings.Join(path[:depth+1], "."))
		}
		from, to = start+1, end
	}
	return start, end, nil
}

func (d *doc) unique(key string) (start, end int, err error) {
	start = -1
	for i, line := range d.lines {
		if strings.TrimSpace(line) == key+":" {
			if start >= 0 {
				return 0, 0, fmt.Errorf("%s: more than one %s", d.path, key)
			}
			start = i
		}
	}
	if start < 0 {
		return 0, 0, fmt.Errorf("%s: no %s", d.path, key)
	}
	return start, d.end(start), nil
}

func (d *doc) splice(start, end int, lines []string) {
	d.lines = append(d.lines[:start:start], append(lines, d.lines[end:]...)...)
}

func (d *doc) remove(path ...string) error {
	start, end, err := d.find(path...)
	if err != nil {
		return err
	}
	d.splice(start, end, nil)
	return nil
}

func (d *doc) body(path ...string) ([]string, error) {
	start, end, err := d.find(path...)
	if err != nil {
		return nil, err
	}
	return append([]string(nil), d.lines[start+1:end]...), nil
}

func (d *doc) entry(start, end int, name string) ([]string, error) {
	for i := start + 1; i < end; i++ {
		if !strings.Contains(d.lines[i], name) {
			continue
		}
		indent := indentOf(d.lines[i])
		lines := []string{d.lines[i][indent:]}
		for i++; i < end && indentOf(d.lines[i]) > indent; i++ {
			lines = append(lines, d.lines[i][indent:])
		}
		return lines, nil
	}
	return nil, fmt.Errorf("%s: no %s", d.path, name)
}

func (d *doc) setScalar(value string, path ...string) error {
	start, end, err := d.find(path...)
	if err != nil {
		return err
	}
	line := d.lines[start]
	d.splice(start, end, []string{line[:strings.Index(line, ":")+1] + " " + value})
	return nil
}

func indented(indent int, lines []string) []string {
	out := make([]string, len(lines))
	pad := strings.Repeat(" ", indent)
	for i, line := range lines {
		if line != "" {
			out[i] = pad + line
		}
	}
	return out
}

func (d *doc) setBody(start, end int, body []string, empty string) {
	line := d.lines[start]
	key := line[:strings.Index(line, ":")+1]
	if len(body) == 0 {
		d.splice(start, end, []string{key + " " + empty})
		return
	}
	indent := indentOf(line) + 2
	if end > start+1 {
		indent = indentOf(d.lines[start+1])
	}
	d.splice(start, end, append([]string{key}, indented(indent, body)...))
}

func (d *doc) replace(old, replacement string) error {
	replaced := false
	for i, line := range d.lines {
		if strings.Contains(line, old) {
			d.lines[i] = strings.ReplaceAll(line, old, replacement)
			replaced = true
		}
	}
	if !replaced {
		return fmt.Errorf("%s: no %s", d.path, old)
	}
	return nil
}

var (
	plainYAML   = regexp.MustCompile(`^[A-Za-z/][A-Za-z0-9@._/+-]*(:[A-Za-z0-9@._/+-]+)*$`)
	yamlKeyword = regexp.MustCompile(`(?i)^(true|false|yes|no|on|off|null|y|n)$`)
)

func yamlString(value string) string {
	if plainYAML.MatchString(value) && !yamlKeyword.MatchString(value) {
		return value
	}
	return strconv.Quote(value)
}
