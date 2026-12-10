package jrt

import (
	"bufio"
	"bytes"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// ResourceBundle is java.util.ResourceBundle backed by a <name>.properties file in the registered
// resource FS (RegisterResources). No locale fallback chain: only the base bundle is read.
type ResourceBundle struct {
	name   string
	values map[string]string
}

// MissingResourceException is java.util.MissingResourceException.
type MissingResourceException struct {
	Message   string
	ClassName string
	Key       string
}

// NewMissingResourceException is new MissingResourceException(message, className, key).
func NewMissingResourceException(message, className, key string) *MissingResourceException {
	return &MissingResourceException{Message: message, ClassName: className, Key: key}
}

func (e *MissingResourceException) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return "MissingResourceException: " + e.Key
}

// NumberFormatException is java.lang.NumberFormatException.
type NumberFormatException struct{ Input string }

func (e *NumberFormatException) Error() string {
	return "NumberFormatException: For input string: \"" + e.Input + "\""
}

// MessageFormat only names the static MessageFormatFormat (java.text.MessageFormat.format).
type MessageFormat struct{}

// Read on first GetString: a package var initializer may run before the embedding package registers its FS.
func ResourceBundleGetBundle(name string) *ResourceBundle { return &ResourceBundle{name: name} }

// load reads the bundle's properties on first use and returns them.
func (b *ResourceBundle) load() map[string]string {
	if b.values == nil {
		data, ok := readResource(b.name + ".properties")
		if !ok {
			panic(&MissingResourceException{Key: b.name})
		}
		b.values = parseProperties(data)
	}
	return b.values
}

// GetKeys is ResourceBundle.getKeys(): an Enumeration over a snapshot of the bundle's keys.
func (b *ResourceBundle) GetKeys() *Iterator {
	keys := &List{}
	for k := range b.load() {
		keys.Add(k)
	}
	return keys.Iterator()
}

func (b *ResourceBundle) GetString(key string) string {
	v, ok := b.load()[key]
	if !ok {
		panic(&MissingResourceException{Key: key})
	}
	return v
}

// parseProperties reads the java.util.Properties text format: comments, key=value/key:value/
// key value, backslash line continuation and escapes (\n, \t, \uXXXX).
func parseProperties(data []byte) map[string]string {
	values := map[string]string{}
	sc := bufio.NewScanner(bytes.NewReader(data))
	logical := ""
	for sc.Scan() {
		line := strings.TrimLeft(sc.Text(), " \t\f")
		if logical == "" && (line == "" || line[0] == '#' || line[0] == '!') {
			continue
		}
		if trailingBackslashes(line)%2 == 1 {
			logical += line[:len(line)-1]
			continue
		}
		logical += line
		key, value := splitProperty(logical)
		values[unescapeProperty(key)] = unescapeProperty(value)
		logical = ""
	}
	return values
}

func trailingBackslashes(s string) int {
	n := 0
	for i := len(s) - 1; i >= 0 && s[i] == '\\'; i-- {
		n++
	}
	return n
}

func splitProperty(line string) (string, string) {
	for i := 0; i < len(line); i++ {
		switch line[i] {
		case '\\':
			i++
		case '=', ':', ' ', '\t', '\f':
			rest := strings.TrimLeft(line[i:], " \t\f")
			if rest != "" && (rest[0] == '=' || rest[0] == ':') {
				rest = strings.TrimLeft(rest[1:], " \t\f")
			}
			return line[:i], rest
		}
	}
	return line, ""
}

func unescapeProperty(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 == len(s) {
			b.WriteByte(s[i])
			continue
		}
		i++
		switch s[i] {
		case 'n':
			b.WriteByte('\n')
		case 't':
			b.WriteByte('\t')
		case 'r':
			b.WriteByte('\r')
		case 'f':
			b.WriteByte('\f')
		case 'u':
			if r, err := strconv.ParseUint(s[i+1:min(i+5, len(s))], 16, 32); err == nil && i+4 < len(s) {
				b.WriteRune(rune(r))
				i += 4
				continue
			}
			b.WriteByte('u')
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

// MessageFormatFormat is MessageFormat.format(pattern, args): {n} and {n,type,style} are replaced by
// fmt.Sprint(args[n]), a char (uint16) by its character, and ” is a literal quote. Not supported:
// the number and date formatting of type and style, quoted literal sections.
func MessageFormatFormat(pattern string, args []any) string {
	var b strings.Builder
	for i := 0; i < len(pattern); i++ {
		c := pattern[i]
		if c == '\'' && i+1 < len(pattern) && pattern[i+1] == '\'' {
			b.WriteByte('\'')
			i++
			continue
		}
		end := strings.IndexByte(pattern[i:], '}')
		if c != '{' || end < 0 {
			b.WriteByte(c)
			continue
		}
		index, _, _ := strings.Cut(pattern[i+1:i+end], ",")
		n, err := strconv.Atoi(index)
		if err != nil || n < 0 || n >= len(args) {
			b.WriteString(pattern[i : i+end+1])
		} else if c, ok := args[n].(uint16); ok {
			b.WriteRune(rune(c))
		} else {
			b.WriteString(fmt.Sprint(args[n]))
		}
		i += end
	}
	return b.String()
}

// ParseInt is Integer.parseInt: a NumberFormatException panic on bad input or int overflow.
func ParseInt(s string) int32 {
	n, err := strconv.ParseInt(s, 10, 32)
	if err != nil {
		panic(&NumberFormatException{Input: s})
	}
	return int32(n)
}

// ParseLong is Long.parseLong/Long.valueOf(String).
func ParseLong(s string) int64 {
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		panic(&NumberFormatException{Input: s})
	}
	return n
}

// IndexFrom is String.indexOf(str, fromIndex) in UTF-16 units.
func IndexFrom(s, needle string, from int32) int32 {
	if from < 0 {
		from = 0
	}
	if isASCIICached(s) {
		if int(from) > len(s) {
			return -1
		}
		if i := strings.Index(s[from:], needle); i >= 0 {
			return from + int32(i)
		}
		return -1
	}
	u := ToChars(s)
	n := ToChars(needle)
	for i := int(from); i+len(n) <= len(u); i++ {
		if slices.Equal(u[i:i+len(n)], n) {
			return int32(i)
		}
	}
	return -1
}

// LastIndexOf is String.lastIndexOf(str) in UTF-16 units.
func LastIndexOf(s, needle string) int32 {
	if isASCII(s) {
		return int32(strings.LastIndex(s, needle))
	}
	u := ToChars(s)
	n := ToChars(needle)
	for i := len(u) - len(n); i >= 0; i-- {
		if slices.Equal(u[i:i+len(n)], n) {
			return int32(i)
		}
	}
	return -1
}

// LastIndexOfFrom is String.lastIndexOf(str, fromIndex) in UTF-16 units: no match may start
// after fromIndex, a larger fromIndex clamps to the last possible start, and a negative one
// finds nothing.
func LastIndexOfFrom(s, needle string, from int32) int32 {
	if from < 0 {
		return -1
	}
	if isASCII(s) {
		last := len(s) - len(needle)
		if int(from) < last {
			last = int(from)
		}
		if last < 0 {
			return -1
		}
		return int32(strings.LastIndex(s[:last+len(needle)], needle))
	}
	u := ToChars(s)
	n := ToChars(needle)
	last := len(u) - len(n)
	if int(from) < last {
		last = int(from)
	}
	for i := last; i >= 0; i-- {
		if slices.Equal(u[i:i+len(n)], n) {
			return int32(i)
		}
	}
	return -1
}

// ClassGetResourceAsStream is Class.getResourceAsStream: the class is ignored, names resolve
// against the one registered resource FS.
func ClassGetResourceAsStream(class any, name string) InputStream {
	return GetResourceAsStream(name)
}

// DoubleCompare is Double.compare: NaN sorts last and equals itself, -0.0 < 0.0.
func DoubleCompare(a, b float64) int32 {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	case a != a && b != b:
		return 0
	case a != a:
		return 1
	case b != b:
		return -1
	case a == 0 && math.Signbit(a) != math.Signbit(b):
		if math.Signbit(a) {
			return -1
		}
		return 1
	}
	return 0
}

// DoubleToString is Double.toString for the plain decimal range ("1.0", not "1").
func DoubleToString(f float64) string {
	s := strconv.FormatFloat(f, 'f', -1, 64)
	if !strings.ContainsAny(s, ".IN") {
		s += ".0"
	}
	return s
}

// Split is String.split(regex): trailing empty strings are dropped.
func Split(s, regex string) []string {
	parts := regexp.MustCompile(regex).Split(s, -1)
	for len(parts) > 1 && parts[len(parts)-1] == "" {
		parts = parts[:len(parts)-1]
	}
	return parts
}

// StringTokenizer is java.util.StringTokenizer over a set of delimiter characters.
type StringTokenizer struct{ tokens []string }

func NewStringTokenizer(s string, delim ...string) *StringTokenizer {
	delims := " \t\n\r\f"
	if len(delim) > 0 {
		delims = delim[0]
	}
	return &StringTokenizer{strings.FieldsFunc(s, func(r rune) bool { return strings.ContainsRune(delims, r) })}
}

func (t *StringTokenizer) HasMoreTokens() bool { return len(t.tokens) > 0 }

func (t *StringTokenizer) NextToken() string {
	tok := t.tokens[0]
	t.tokens = t.tokens[1:]
	return tok
}

// Format is String.format(fmt, args...) for the conversions Go shares with Java (%d %s %x %02X); %n is a newline.
func Format(format string, args []any) string {
	return fmt.Sprintf(strings.ReplaceAll(format, "%n", "\n"), args...)
}
