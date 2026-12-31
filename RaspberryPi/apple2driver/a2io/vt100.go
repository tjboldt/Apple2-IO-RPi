// Copyright Terence J. Boldt (c)2021-2024
// Use of this source code is governed by an MIT
// license that can be found in the LICENSE file.

// This file contains VT100 terminal emulation

package a2io

import (
	"fmt"
	"strconv"
	"strings"
)

var escapeSequence string
var operatingSystemSequence bool
var oscEscape bool
var windowTop int
var windowBottom = 23
var applicationMode = false

func sendCharacter(comm A2Io, b byte) {
	// Consume OSC sequences until BEL or ST (ESC backslash).
	if operatingSystemSequence {
		if b == 0x07 || b == 0x9c || (oscEscape && b == '\\') {
			operatingSystemSequence = false
			oscEscape = false
			escapeSequence = ""
			return
		}

		oscEscape = b == 0x1b
		return
	}

	if b == 0x1b {
		escapeSequence = "^["
		return
	}
	if b == 0x0d {
		terminalWrite(comm, 'H')
		terminalWrite(comm, 0)
		return
	}
	if b > 0x0d && b < 0x20 || b > 0x80 && b < 0xa0 {
		return
	}
	if b >= 0xa0 {
		terminalWrite(comm, '+'|0x80)
		return
	}
	if len(escapeSequence) > 0 {
		// Parse the escape codes that don't end with a letter
		escapeSequence += string(b)
		if len(escapeSequence) > 256 {
			escapeSequence = ""
			operatingSystemSequence = false
			return
		}

		if escapeSequence == "^[]" {
			operatingSystemSequence = true
			return
		}
		if operatingSystemSequence {
			if b == 0x07 {
				operatingSystemSequence = false
				escapeSequence = ""
			}
			return
		}
		// save cursor
		if escapeSequence == "^[7" {
			escapeSequence = ""
		}
		// restore cursor
		if escapeSequence == "^[8" {
			escapeSequence = ""
		}
		if escapeSequence == "^[>" {
			// this sequence is undocumented and shows up exiting "top" command
			escapeSequence = ""
		}
		if (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') {

			if escapeSequence == "^[[?2004h" ||
				escapeSequence == "^[[?2004l" {
				escapeSequence = ""
				return
			}

			if b == 'G' && strings.HasPrefix(escapeSequence, "^[[") {
				param := strings.TrimSuffix(
					strings.TrimPrefix(escapeSequence, "^[["),
					"G",
				)
				col, err := strconv.Atoi(param)
				if err != nil || col < 1 {
					col = 1
				}
				if col > 79 {
					col = 79
				}
				terminalWrite(comm, 'H')
				terminalWrite(comm, byte(col-1))
				escapeSequence = ""
				return
			}

			// Parse simple escape codes
			switch escapeSequence {
			// Set/clear application mode for cursor
			case "^[[?1h":
				applicationMode = true
				escapeSequence = ""
				return
			case "^[[?1l":
				applicationMode = false
				terminalWrite(comm, 'T')
				terminalWrite(comm, 0x00)
				terminalWrite(comm, 'B')
				terminalWrite(comm, 0x18)
				escapeSequence = ""
				return
			// Tab to home position
			case "^[[f", "^[[;f":
				terminalWrite(comm, 0x19) // ^Y moves to home position
				escapeSequence = ""
				return
			// Clear screen
			case "^[[2J", "^[[c":
				terminalWrite(comm, 0x0c) // ^L clears the screen
				escapeSequence = ""
				return
			case "^[D":
				terminalWrite(comm, 0x17) // ^W scrolls up
				escapeSequence = ""
				return
			case "^[[K", "^[[0K":
				terminalWrite(comm, 0x1d) // ^] clears to end of line
				escapeSequence = ""
				return
			case "^[[2K":
				terminalWrite(comm, 0x1a) // ^Z clears line
				escapeSequence = ""
				return
			case "^[M":
				terminalWrite(comm, 0x16) // ^V scrolls down
				escapeSequence = ""
				return
			case "^[[J":
				terminalWrite(comm, 0x0b) // ^K clears to end of screen
				escapeSequence = ""
				return
			case "^[[7m":
				terminalWrite(comm, 0x0f) // ^O inverse video
				escapeSequence = ""
				return
			case "^[[m", "^[[0m", "^[[0;7m", "^[[0;1m":
				terminalWrite(comm, 0x0e) // ^N normal video
				escapeSequence = ""
				return
			}

			// Interpret ANSI text attributes in monochrome.
			if b == 'm' && strings.HasPrefix(escapeSequence, "^[[") {
				params := strings.TrimSuffix(
					strings.TrimPrefix(escapeSequence, "^[["),
					"m",
				)

				fields := strings.Split(params, ";")

				for i := 0; i < len(fields); i++ {
					field := fields[i]
					if field == "" {
						field = "0"
					}

					n, err := strconv.Atoi(field)
					if err != nil {
						continue
					}

					switch n {
					case 0, 27:
						terminalWrite(comm, 0x0e)
					case 7:
						terminalWrite(comm, 0x0f)
					case 38, 48, 58:
						// Consume extended color parameters.
						if i+1 < len(fields) {
							switch fields[i+1] {
							case "5":
								i += 2
							case "2":
								i += 4
							default:
								i++
							}
						}
					default:
						// Unsupported visual attributes
						// have no monochrome equivalent.
					}
				}

				escapeSequence = ""
				return
			}

			// Parse escape codes that need further parsing
			switch b {
			// Set cursor location
			case 'H', 'f':
				if escapeSequence == "^[[H" || escapeSequence == "^[[;H" {
					terminalWrite(comm, 0x19) // ^Y moves to home position
					escapeSequence = ""
				} else {
					var ignore string
					var htab, vtab int
					fmt.Sscanf(escapeSequence, "^[[%d;%d%s", &vtab, &htab, &ignore)
					htab--
					vtab--
					if htab < 0 { // this occastionally gets called with 0 that becomes -1
						htab = 0
					}
					if vtab > 23 { // top command sets vtab 25 on exit even in 24 line mode
						vtab = 23
					}
					if htab > 78 {
						htab = 78
					}
					if htab < 0 {
						htab = 0
					}
					if vtab > 23 {
						vtab = 23
					}
					if vtab < 0 {
						vtab = 0
					}
					terminalWrite(comm, 'H')
					terminalWrite(comm, byte(htab))
					terminalWrite(comm, 'V')
					terminalWrite(comm, byte(vtab))
					escapeSequence = ""
				}
			case 'r':
				fmt.Sscanf(escapeSequence, "^[[%d;%dr", &windowTop, &windowBottom)
				windowTop--
				terminalWrite(comm, 'T')
				terminalWrite(comm, byte(windowTop))
				terminalWrite(comm, 'B')
				terminalWrite(comm, byte(windowBottom))
				escapeSequence = ""
			case 'A':
				if escapeSequence == "^[[A" || escapeSequence == "^[A" {
					terminalWrite(comm, 'U')
				} else {
					var up int
					fmt.Sscanf(escapeSequence, "^[[%dA", &up)
					for i := 0; i < up; i++ {
						terminalWrite(comm, 'U')
					}
				}
				escapeSequence = ""
			case 'B':
				if escapeSequence == "^[(B" || escapeSequence == "^[)B" || escapeSequence == "^[B" {
					escapeSequence = ""
				} else if escapeSequence == "^[[B" {
					terminalWrite(comm, 0x0a)
				} else {
					var down int
					fmt.Sscanf(escapeSequence, "^[[%dB", &down)
					for i := 0; i < down; i++ {
						terminalWrite(comm, 0x0a)
					}
				}
				escapeSequence = ""
			case 'C':
				if escapeSequence == "^[[C" || escapeSequence == "^[C" {
					terminalWrite(comm, 0x1c)
				} else {
					var right int
					fmt.Sscanf(escapeSequence, "^[[%dC", &right)
					for i := 0; i < right; i++ {
						terminalWrite(comm, 0x1c)
					}
				}
				escapeSequence = ""
			case 'D':
				if escapeSequence == "^[[D" {
					terminalWrite(comm, 0x08)
				} else {
					var left int
					fmt.Sscanf(escapeSequence, "^[[%dD", &left)
					for i := 0; i < left; i++ {
						terminalWrite(comm, 0x08)
					}
				}
				escapeSequence = ""
			}
			if len(escapeSequence) > 0 {
				fmt.Printf("Unhandled escape sequence: %s\n", escapeSequence)
			}
			escapeSequence = ""
			return
		}
		return
	}
	switch b {
	// convert LF to CR for Apple II compatiblity
	case 10:
		b = 13
	case 13:
		return
	// convert TAB to spaces
	case 9:
		b = ' '
		b |= 0x80
		terminalWrite(comm, b)
	}
	b |= 0x80
	terminalWrite(comm, b)
}

func readCharacter(comm A2Io) (string, error) {
	b, err := comm.ReadByte(true)
	var s = string(b)
	if err == nil {
		if b >= 0x80 {
			s = "\033" + string(b&0x7f)
		} else {
			if applicationMode {
				switch b {
				case 0x0b: // up
					s = "\033OA"
				case 0x0a: // down
					s = "\033OB"
				case 0x15: // right
					s = "\033OC"
				case 0x08: // left
					s = "\033OD"
				case 0x0d: // return
					s = string(byte(0x0d))
				}
			} else {
				switch b {
				case 0x0b: // up
					s = "\033[A"
				case 0x0a: // down
					s = "\033[B"
				case 0x15: // right
					s = "\033[C"
				case 0x08: // left
					s = "\033[D"
				case 0x0d: // return
					s = string(byte(0x0d))
				}
			}
		}
	}
	return s, err
}

func terminalWrite(comm A2Io, b byte) {
	if err := comm.WriteByte(b); err != nil {
		fmt.Printf("Terminal GPIO write failed: byte=%02X error=%v\n", b, err)
	}
}
