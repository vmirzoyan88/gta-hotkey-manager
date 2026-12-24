package main

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// Combo is one key with optional modifiers. VK is the Windows virtual-key code; the wheel has codes of its own.
type Combo struct {
	Mods int `json:"m"`
	VK   int `json:"k"`
}

const (
	modCtrl  = 1
	modAlt   = 2
	modShift = 4
	wheelUp  = 0x100
	wheelDn  = 0x101
)

// The name shown in the window for every key the tool knows.
var display = map[int]string{
	1: "Left Click", 2: "Right Click", 4: "Middle Click", 5: "Mouse 4", 6: "Mouse 5", wheelUp: "Wheel Up", wheelDn: "Wheel Down",
	8: "Backspace", 9: "Tab", 13: "Enter", 16: "Shift", 17: "Ctrl", 18: "Alt", 19: "Pause", 20: "Caps Lock", 27: "Esc", 32: "Space",
	33: "Page Up", 34: "Page Down", 35: "End", 36: "Home", 37: "Left", 38: "Up", 39: "Right", 40: "Down", 45: "Insert", 46: "Delete",
	106: "Num *", 107: "Num +", 109: "Num -", 110: "Num .", 111: "Num /", 144: "Num Lock", 145: "Scroll Lock",
	160: "Left Shift", 161: "Right Shift", 162: "Left Ctrl", 163: "Right Ctrl", 164: "Left Alt", 165: "Right Alt",
	186: ";", 187: "=", 188: ",", 189: "-", 190: ".", 191: "/", 192: "`", 219: "[", 220: "\\", 221: "]", 222: "'",
}

func init() {
	for c := '0'; c <= '9'; c++ {
		display[int(c)] = string(c)
		display[96+int(c-'0')] = "Num " + string(c)
	}
	for c := 'A'; c <= 'Z'; c++ {
		display[int(c)] = string(c)
	}
	for i := 1; i <= 24; i++ {
		display[111+i] = "F" + strconv.Itoa(i)
	}
	buildCodecs()
}

func comboName(c Combo) string {
	s := ""
	if c.Mods&modCtrl != 0 {
		s += "Ctrl + "
	}
	if c.Mods&modAlt != 0 {
		s += "Alt + "
	}
	if c.Mods&modShift != 0 {
		s += "Shift + "
	}
	n, ok := display[c.VK]
	if !ok {
		n = fmt.Sprintf("Key 0x%02X", c.VK)
	}
	return s + n
}

func combosName(cs []Combo) string {
	if len(cs) == 0 {
		return "None"
	}
	var p []string
	for _, c := range cs {
		p = append(p, comboName(c))
	}
	return strings.Join(p, " or ")
}

// Codec turns a mod's own way of writing keys into combos and back.
type Codec struct {
	Names    map[int]string // how this mod spells a key
	Alias    map[string]int // other spellings it may contain (lower case)
	Numeric  string         // "", "dec" or "hex": writes the key as a number
	Mods     bool           // Ctrl+ Alt+ Shift+ allowed
	Max      int            // how many alternatives
	None     string         // how "no key" is written; NoNone when there has to be a key
	NoNone   bool
	Quote    bool // "F8" in a script
	Fallback bool // a key without a name may be written 0xNN
	Not      map[int]string
}

var codecs = map[string]*Codec{}

func norm(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

func (c *Codec) parseKey(s string) (int, bool) {
	n := norm(s)
	// in a file that uses codes, 56 is a code and not the digit keys
	if c.Numeric != "" {
		if v, err := strconv.Atoi(n); err == nil && v > 0 && v < 256 {
			return v, true
		}
	}
	if v, ok := c.Alias[n]; ok {
		return v, true
	}
	for vk, name := range c.Names {
		if strings.ToLower(name) == n {
			return vk, true
		}
	}
	if strings.HasPrefix(n, "0x") {
		if v, err := strconv.ParseInt(n[2:], 16, 32); err == nil && v > 0 && v < 256 {
			return int(v), true
		}
	}
	return 0, false
}

func (c *Codec) parse(raw string) ([]Combo, bool) {
	raw = strings.TrimSpace(raw)
	if c.Quote {
		raw = strings.Trim(raw, `"`)
	}
	n := norm(raw)
	if n == "" || n == "none" || n == "off" || (c.Numeric != "" && n == "0") || (c.None != "" && n == norm(c.None)) {
		return nil, true
	}
	parts := []string{raw}
	if c.Max > 1 {
		parts = strings.Split(raw, ",")
	}
	var out []Combo
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		var k Combo
		if c.Mods {
			for more := true; more; {
				more = false
				l := strings.ToLower(p)
				for pre, m := range map[string]int{"ctrl+": modCtrl, "alt+": modAlt, "shift+": modShift} {
					if strings.HasPrefix(l, pre) && len(l) > len(pre) {
						k.Mods |= m
						p = strings.TrimSpace(p[len(pre):])
						more = true
						break
					}
				}
			}
		}
		vk, ok := c.parseKey(p)
		if !ok {
			return nil, false
		}
		k.VK = vk
		out = append(out, k)
	}
	return out, true
}

func (c *Codec) allowed(vk int) bool {
	if c.Not[vk] != "" {
		return false
	}
	if _, ok := c.Names[vk]; ok {
		return true
	}
	return c.Fallback && vk > 0 && vk < 256 && display[vk] != ""
}

func (c *Codec) format(cs []Combo) (string, error) {
	if len(cs) == 0 {
		if c.NoNone {
			return "", fmt.Errorf("this one always needs a key")
		}
		return c.None, nil
	}
	if len(cs) > c.Max {
		return "", fmt.Errorf("only %d key(s) fit here", c.Max)
	}
	var out []string
	for _, k := range cs {
		if why := c.Not[k.VK]; why != "" {
			return "", fmt.Errorf("%s can't be used here: %s", comboName(Combo{0, k.VK}), why)
		}
		if !c.allowed(k.VK) {
			return "", fmt.Errorf("this mod doesn't accept %s", comboName(Combo{0, k.VK}))
		}
		if k.Mods != 0 && !c.Mods {
			return "", fmt.Errorf("this mod doesn't accept Ctrl, Alt or Shift combinations")
		}
		s := ""
		if k.Mods&modCtrl != 0 {
			s += "Ctrl+"
		}
		if k.Mods&modAlt != 0 {
			s += "Alt+"
		}
		if k.Mods&modShift != 0 {
			s += "Shift+"
		}
		switch {
		case c.Numeric == "dec":
			s += strconv.Itoa(k.VK)
		case c.Numeric == "hex":
			s += fmt.Sprintf("0x%02X", k.VK)
		default:
			if n, ok := c.Names[k.VK]; ok {
				s += n
			} else {
				s += fmt.Sprintf("0x%02X", k.VK)
			}
		}
		out = append(out, s)
	}
	r := strings.Join(out, ", ")
	if c.Quote {
		r = `"` + strings.ReplaceAll(r, `\`, `\\`) + `"`
	}
	return r, nil
}

func (c *Codec) allowedList() []int {
	var l []int
	for vk := range display {
		if c.allowed(vk) {
			l = append(l, vk)
		}
	}
	sort.Ints(l)
	return l
}

func buildCodecs() {
	merge := func(ms ...map[int]string) map[int]string {
		o := map[int]string{}
		for _, m := range ms {
			for k, v := range m {
				o[k] = v
			}
		}
		return o
	}
	abc, digits, fkeys, fhigh, num := map[int]string{}, map[int]string{}, map[int]string{}, map[int]string{}, map[int]string{}
	for i := 'A'; i <= 'Z'; i++ {
		abc[int(i)] = string(i)
	}
	for i := 0; i < 10; i++ {
		digits[48+i] = strconv.Itoa(i)
		num[96+i] = "Numpad" + strconv.Itoa(i)
	}
	for i := 1; i <= 12; i++ {
		fkeys[111+i] = "F" + strconv.Itoa(i)
		fhigh[123+i] = "F" + strconv.Itoa(12+i)
	}
	all := map[int]string{}
	for k, v := range display {
		if k < 256 {
			all[k] = v
		}
	}
	// friendly spellings any number-style file may use
	alias := map[string]int{"pgup": 33, "pageup": 33, "pgdn": 34, "pagedown": 34, "scroll": 145, "scrolllock": 145, "capslock": 20, "ins": 45, "del": 46,
		"control": 17, "escape": 27, "return": 13, "back": 8, "backspace": 8}
	for i := 0; i < 10; i++ {
		alias["numpad"+strconv.Itoa(i)] = 96 + i
		alias["num"+strconv.Itoa(i)] = 96 + i
	}

	// VODKA bindings.ini
	bind := merge(abc, digits, fkeys, map[int]string{20: "CapsLock", 16: "Shift", 17: "Ctrl", 18: "Alt", 1: "Mouse1", 2: "Mouse2", 4: "Mouse3", 5: "Mouse4", 6: "Mouse5",
		wheelUp: "WheelUp", wheelDn: "WheelDown", 37: "Left", 38: "Up", 39: "Right", 40: "Down", 32: "Space", 13: "Enter", 8: "Backspace", 9: "Tab", 27: "Esc"})
	for i := 0; i < 10; i++ {
		bind[96+i] = "Num" + strconv.Itoa(i)
	}
	codecs["bindings"] = &Codec{Names: bind, Max: 4, None: "none", Fallback: true}
	codecs["bindings1"] = &Codec{Names: bind, Max: 1, None: "none", Fallback: true}

	low := map[int]string{}
	for k, v := range fkeys {
		low[k] = strings.ToLower(v)
	}
	codecs["vodkaPanel"] = &Codec{Names: low, Max: 1, None: "off", Not: map[int]string{121: "VODKA keeps F10 for its settings menu"}}
	codecs["vodkaMenu"] = &Codec{Names: map[int]string{112: "f1", 113: "f2", 114: "f3", 115: "f4", 121: "f10"}, Max: 1, NoNone: true}
	codecs["vodkaFP"] = &Codec{Names: map[int]string{118: "f7"}, Max: 1, None: "off"}

	// Kerosene: its own names, and the keys VODKA keeps for itself
	ker := merge(abc, digits, fkeys, map[int]string{45: "Insert", 36: "Home", 35: "End", 33: "Page Up", 34: "Page Down", 46: "Delete", 106: "Num *", 111: "Num /", 109: "Num -",
		107: "Num +", 145: "Scroll Lock", 19: "Pause", 105: "Num 9", 110: "Num .", 186: ";", 222: "'", 188: ",", 190: ".", 191: "/", 219: "[", 221: "]", 187: "="})
	for _, w := range "WASD" {
		delete(ker, int(w))
	}
	res := map[int]string{}
	for i := 116; i <= 121; i++ {
		res[i] = "VODKA uses F5 to F10 itself, so Kerosene ignores them"
	}
	res[219], res[221] = "VODKA uses it for aim sensitivity", "VODKA uses it for aim sensitivity"
	codecs["kerosene"] = &Codec{Names: ker, Max: 1, None: "none", Not: res}
	codecs["keroseneMenu"] = &Codec{Names: ker, Max: 1, NoNone: true, Not: res}
	codecs["keroseneAny"] = &Codec{Names: ker, Max: 1, None: "none"}
	codecs["keroseneAnyMenu"] = &Codec{Names: ker, Max: 1, NoNone: true}
	codecs["keroseneBind"] = &Codec{Names: merge(ker, map[int]string{87: "W", 65: "A", 83: "S", 68: "D", 32: "Space", 9: "Tab", 97: "Num 1", 99: "Num 3", 103: "Num 7"}), Max: 1, None: "none", Mods: true, Not: res}

	// BBC intimacy-keys.ini
	codecs["visf"] = &Codec{Names: merge(abc, digits, fkeys, num, map[int]string{8: "Backspace", 9: "Tab", 13: "Enter", 32: "Space", 45: "Insert", 46: "Delete", 36: "Home", 35: "End",
		33: "PageUp", 34: "PageDown", 37: "Left", 39: "Right", 38: "Up", 40: "Down", 111: "NumpadDiv", 106: "NumpadMul", 107: "NumpadAdd", 109: "NumpadSub",
		219: "LeftBracket", 221: "RightBracket", 187: "Plus", 189: "Minus", 186: "Semicolon", 222: "Quote", 188: "Comma", 190: "Period", 191: "Slash", 220: "Backslash", 192: "Tilde",
		16: "Shift", 17: "Ctrl", 18: "Alt", 1: "LMB", 2: "RMB", 4: "MMB", 5: "Mouse4", 6: "Mouse5", wheelUp: "WheelUp", wheelDn: "WheelDown"}), Max: 2, None: "None", Mods: true}

	codecs["modmee"] = &Codec{Names: merge(fkeys, fhigh, map[int]string{45: "INSERT", 36: "HOME", 35: "END", 19: "PAUSE", 145: "SCROLLLOCK"}), Max: 1, NoNone: true,
		Not: map[int]string{115: "Modmee leaves F4 to the trainer menu and would fall back to F5"}}
	codecs["vkdec"] = &Codec{Names: all, Alias: alias, Numeric: "dec", Max: 1, None: "0"}
	codecs["vkhex"] = &Codec{Names: all, Alias: alias, Numeric: "hex", Max: 1, None: ""}
	codecs["vkname"] = &Codec{Names: all, Alias: alias, Max: 1, None: "None"}
	codecs["vicehook"] = &Codec{Names: all, Alias: alias, Numeric: "dec", Max: 1, None: "none"}
	codecs["superman"] = &Codec{Names: all, Numeric: "dec", Max: 1, NoNone: true, Not: map[int]string{27: "Esc cancels in that mod"}}
	noEu := map[int]string{}
	for _, v := range []int{1, 2, 4, 5, 6, 8, 13, 16, 17, 18, 27, 32, 37, 38, 39, 40, 69, 70, 81, 160, 161, 162, 163, 164, 165} {
		noEu[v] = "the mod's menu uses it"
	}
	codecs["euphoria"] = &Codec{Names: all, Numeric: "dec", Max: 1, None: "0", Not: noEu}

	// names vise.input takes
	lu := merge(abc, digits, fkeys, fhigh, map[int]string{32: "SPACE", 16: "SHIFT", 17: "CTRL", 18: "ALT", 160: "LSHIFT", 161: "RSHIFT", 162: "LCTRL", 163: "RCTRL", 164: "LALT", 165: "RALT",
		13: "ENTER", 27: "ESC", 9: "TAB", 8: "BACKSPACE", 19: "PAUSE", 20: "CAPSLOCK", 38: "UP", 40: "DOWN", 37: "LEFT", 39: "RIGHT", 36: "HOME", 35: "END", 33: "PAGEUP", 34: "PAGEDOWN",
		45: "INSERT", 46: "DELETE", 106: "MULTIPLY", 107: "ADD", 109: "SUBTRACT", 110: "DECIMAL", 111: "DIVIDE", 1: "LMB", 2: "RMB", 4: "MMB", 5: "MOUSE4", 6: "MOUSE5",
		186: "SEMICOLON", 187: "EQUALS", 188: "COMMA", 189: "MINUS", 190: "PERIOD", 191: "SLASH", 192: "GRAVE", 219: "LBRACKET", 220: "BACKSLASH", 221: "RBRACKET", 222: "APOSTROPHE"})
	for i := 0; i < 10; i++ {
		lu[96+i] = "NUMPAD" + strconv.Itoa(i)
	}
	codecs["luau"] = &Codec{Names: lu, Alias: map[string]int{"spacebar": 32, "control": 17, "return": 13, "escape": 27, "pgup": 33, "pgdn": 34, "ins": 45, "del": 46, "plus": 187, "tilde": 192,
		"-": 189, "=": 187, "[": 219, "]": 221, ";": 186, "'": 222, ",": 188, ".": 190, "/": 191, "`": 192}, Max: 1, NoNone: true, Quote: true}
}
