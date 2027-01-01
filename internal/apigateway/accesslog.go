package apigateway

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strings"
)

// Everybody chooses the format of an access log: a line of text with variables
// such as $context.status. The app reads it if the line is a JSON object.

// place is where the entries of an access log have a variable.
type place struct {
	path []string // of keys
	// text is true if the value is in quotes, also if it is a number.
	text bool
}

// logFormat is where the entries have each variable, without the leading $context.
type logFormat map[string]place

// bare marks a variable that is not in quotes, such as {"status":$context.status}.
const bare = "bare:"

var contextVariable = regexp.MustCompile(`^(` + bare + `)?\$context\.([\w.-]+)$`)

// parseFormat returns nil if the entries are not JSON.
func parseFormat(format string) logFormat {
	var content map[string]any
	if json.Unmarshal(quoteVariables(format), &content) != nil {
		return nil
	}
	found := logFormat{}
	found.add(nil, content)
	return found
}

func (f logFormat) add(path []string, content map[string]any) {
	for key, value := range content {
		here := append(path[:len(path):len(path)], key)
		switch value := value.(type) {
		case map[string]any:
			f.add(here, value)
		case string:
			if m := contextVariable.FindStringSubmatch(value); m != nil {
				f[m[2]] = place{path: here, text: m[1] == ""}
			}
		}
	}
}

// quoteVariables puts quotes around the variables that have none.
func quoteVariables(format string) []byte {
	var out bytes.Buffer
	inText := false
	for i := 0; i < len(format); i++ {
		c := format[i]
		if inText && c == '\\' && i+1 < len(format) {
			out.WriteByte(c)
			i++
			out.WriteByte(format[i])
			continue
		}
		if c == '"' {
			inText = !inText
		}
		if inText || c != '$' {
			out.WriteByte(c)
			continue
		}
		end := i + 1
		for end < len(format) && (isNameByte(format[end])) {
			end++
		}
		out.WriteString(`"` + bare + format[i:end] + `"`)
		i = end - 1
	}
	return out.Bytes()
}

func isNameByte(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '.' || c == '_' || c == '-'
}

// has reports whether the entries have at least one of the variables.
func (f logFormat) has(names ...string) bool {
	for _, name := range names {
		if _, ok := f[name]; ok {
			return true
		}
	}
	return false
}

// entry is a line of an access log.
type entry struct {
	format  logFormat
	content map[string]any
}

// loneDash is what API Gateway writes for a variable without a value. Without
// quotes, that is no JSON.
var loneDash = regexp.MustCompile(`([:\[,]\s*)-(\s*[,}\]])`)

func (f logFormat) parse(line string) (entry, bool) {
	for _, text := range []string{line, loneDash.ReplaceAllString(line, "${1}null$2")} {
		decoder := json.NewDecoder(strings.NewReader(text))
		decoder.UseNumber()
		var content map[string]any
		if decoder.Decode(&content) == nil && content != nil {
			return entry{f, content}, true
		}
	}
	return entry{}, false
}

// get returns the first of the variables that has a value, or nothing.
func (e entry) get(names ...string) string {
	for _, name := range names {
		if at, ok := e.format[name]; ok {
			if value := lookUp(e.content, at.path); value != "" && value != "-" {
				return value
			}
		}
	}
	return ""
}

func lookUp(content map[string]any, path []string) string {
	for _, key := range path[:len(path)-1] {
		content, _ = content[key].(map[string]any)
	}
	switch value := content[path[len(path)-1]].(type) {
	case string:
		return value
	case json.Number:
		return value.String()
	}
	return ""
}
