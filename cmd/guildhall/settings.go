package main

import (
	"io"
	"os"
	"strings"
)

// takeSettings puts the settings of the systemd service into the environment, for a command run beside it. Its file is for
// root alone, so /usr/local/bin/guildhall (deploy/install.sh) opens it as root and hands it down as file 3.
func takeSettings() error {
	if os.Getenv("GUILDHALL_SETTINGS_FD") != "3" {
		return nil
	}
	f := os.NewFile(3, "the settings")
	defer f.Close()
	text, err := io.ReadAll(f)
	if err != nil {
		return err
	}
	for name, value := range environment(string(text)) {
		if err := os.Setenv(name, value); err != nil {
			return err
		}
	}
	return nil
}

// environment reads an EnvironmentFile= as systemd does (its src/basic/env-file.c), so that the service and a command
// beside it have the same settings, and work on the same database.
func environment(text string) map[string]string {
	const newline, blank = "\r\n", " \t\r\n"
	out := map[string]string{}
	for {
		text = strings.TrimLeft(text, blank)
		if text == "" {
			return out
		}
		if text[0] == '#' || text[0] == ';' {
			end := strings.IndexAny(text, newline)
			if end < 0 {
				return out
			}
			text = text[end:]
			continue
		}
		end := 1 + strings.IndexAny(text[1:], "="+newline) // a line that begins with = assigns nothing
		if end == 0 {
			return out
		}
		name, assigned := strings.TrimRight(text[:end], blank), text[end] == '='
		if text = text[end+1:]; assigned {
			out[name], text = settingValue(text)
		}
	}
}

// settingValue is the value text begins with, and what follows it. Quotes count only before an unquoted part has begun.
func settingValue(text string) (string, string) {
	var v []byte
	quote, bare, solid := byte(0), false, 0 // solid is how much of an unquoted part stays when its last blanks go
	i := 0
	for ; i < len(text); i++ {
		c := text[i]
		line, last := c == '\n' || c == '\r', i+1 == len(text)
		if quote == 0 && line {
			break
		}
		switch {
		case quote == c:
			quote = 0
		case quote == '"' && c == '\\':
			if last {
				continue
			}
			i++
			if c = text[i]; strings.IndexByte("\"\\`$", c) < 0 && c != '\n' {
				v = append(v, '\\')
			}
			if c != '\n' {
				v = append(v, c)
			}
		case quote != 0:
			v = append(v, c)
		case c == '\\':
			if i++; !last && text[i] != '\n' && text[i] != '\r' { // a line that goes on
				v = append(v, text[i])
			}
			bare, solid = true, len(v)
		case !bare && (c == '"' || c == '\''):
			quote = c
		case c == ' ' || c == '\t':
			if bare {
				v = append(v, c)
			}
		default:
			v = append(v, c)
			bare, solid = true, len(v)
		}
	}
	if bare {
		v = v[:solid]
	}
	return string(v), text[min(i, len(text)):]
}
