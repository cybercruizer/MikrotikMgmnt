package ros

import (
	"regexp"
	"strings"
)

// TableData represents structured RouterOS output for display in a scrollable WinBox table.
type TableData struct {
	Columns []string
	Rows    []map[string]string
	Raw     string
}

var terseLineRe = regexp.MustCompile(`^\s*(\d+)\s+(?:([A-Za-z*]+)\s+)?(.*)$`)

// ParseTerse parses RouterOS `print terse` output into columns and rows.
// preferredCols orders columns nicely and ignores noise unless preferredCols is empty.
func ParseTerse(raw string, preferredCols []string) TableData {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return TableData{Raw: raw}
	}

	lines := strings.Split(raw, "\n")
	var rows []map[string]string
	seenCols := make(map[string]bool)
	var discoveredCols []string

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "Flags:") || strings.HasPrefix(trimmed, "Columns:") {
			continue
		}

		// Handle key=value lines with optional index + flags prefix
		row := make(map[string]string)
		rest := trimmed
		if m := terseLineRe.FindStringSubmatch(line); m != nil && strings.Contains(m[3], "=") {
			row["#"] = m[1]
			// Ensure the flag token isn't actually a key=value pair
			if m[2] != "" && !strings.Contains(m[2], "=") {
				row["flags"] = m[2]
			}
			rest = m[3]
		} else if !strings.Contains(trimmed, "=") {
			continue
		}

		kv := parseKeyValues(rest)
		if len(kv) == 0 {
			continue
		}
		for k, v := range kv {
			row[k] = v
			if !seenCols[k] {
				seenCols[k] = true
				discoveredCols = append(discoveredCols, k)
			}
		}
		if _, ok := row["#"]; ok && !seenCols["#"] {
			seenCols["#"] = true
			discoveredCols = append([]string{"#"}, discoveredCols...)
		}
		if _, ok := row["flags"]; ok && !seenCols["flags"] {
			seenCols["flags"] = true
			discoveredCols = append(discoveredCols, "flags")
		}
		rows = append(rows, row)
	}

	if len(rows) == 0 {
		return TableData{Raw: raw}
	}

	var cols []string
	if len(preferredCols) > 0 {
		for _, c := range preferredCols {
			if seenCols[c] || c == "#" || c == "flags" {
				// Include flags column only if at least one row has flags
				if c == "flags" {
					hasFlag := false
					for _, r := range rows {
						if r["flags"] != "" {
							hasFlag = true
							break
						}
					}
					if !hasFlag {
						continue
					}
				}
				if c == "#" || seenCols[c] || c == "flags" {
					cols = append(cols, c)
				}
			}
		}
	} else {
		cols = discoveredCols
	}

	if len(cols) == 0 {
		cols = discoveredCols
	}

	return TableData{
		Columns: cols,
		Rows:    rows,
		Raw:     raw,
	}
}

// parseKeyValues splits RouterOS terse tokens like:
// `name=ether1 - Uplink comment="WAN ISP" mac-address=DC:2C:6E:11:22:01`
// Handles both quoted values and unquoted values containing spaces (common in RouterOS terse output).
func parseKeyValues(s string) map[string]string {
	out := make(map[string]string)
	n := len(s)
	i := 0

	for i < n {
		// skip spaces
		for i < n && s[i] == ' ' {
			i++
		}
		if i >= n {
			break
		}

		// read key up to '=' or ' '
		keyStart := i
		for i < n && s[i] != '=' && s[i] != ' ' {
			i++
		}
		if i >= n || s[i] != '=' {
			// not a key=value token; skip to next space
			for i < n && s[i] != ' ' {
				i++
			}
			continue
		}
		key := s[keyStart:i]
		i++ // skip '='

		// read value (supports quoted strings with escapes, or unquoted strings with spaces until next key=)
		var val strings.Builder
		if i < n && s[i] == '"' {
			i++ // skip opening quote
			for i < n && s[i] != '"' {
				if s[i] == '\\' && i+1 < n {
					i++
				}
				val.WriteByte(s[i])
				i++
			}
			if i < n && s[i] == '"' {
				i++
			}
		} else {
			valStart := i
			for i < n {
				if s[i] == ' ' && startsKeyValue(s, i+1) {
					break
				}
				i++
			}
			val.WriteString(strings.TrimRight(s[valStart:i], " "))
		}

		if key != "" {
			out[key] = val.String()
		}
	}

	return out
}

// startsKeyValue reports whether s[pos:] begins with a valid RouterOS terse key token followed by '='.
func startsKeyValue(s string, pos int) bool {
	n := len(s)
	for pos < n && s[pos] == ' ' {
		pos++
	}
	if pos >= n {
		return false
	}
	start := pos
	for pos < n && s[pos] != ' ' && s[pos] != '=' {
		c := s[pos]
		isValid := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') ||
			(c >= '0' && c <= '9') || c == '-' || c == '_' || c == '.'
		if !isValid {
			return false
		}
		pos++
	}
	return pos > start && pos < n && s[pos] == '='
}

// ParseKeyValueLines parses RouterOS `/system resource print` or `/system identity print` output.
func ParseKeyValueLines(raw string) [][2]string {
	var pairs [][2]string
	for _, line := range strings.Split(raw, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		idx := strings.IndexByte(trimmed, ':')
		if idx <= 0 {
			continue
		}
		k := strings.TrimSpace(trimmed[:idx])
		v := strings.TrimSpace(trimmed[idx+1:])
		if k != "" {
			pairs = append(pairs, [2]string{k, v})
		}
	}
	return pairs
}
