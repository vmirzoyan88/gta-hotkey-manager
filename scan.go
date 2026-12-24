package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type Binding struct {
	ID       string  `json:"id"`
	Mod      string  `json:"mod"`
	Loader   string  `json:"loader"` // VODKA, Vice or BBC
	Action   string  `json:"action"`
	Combos   []Combo `json:"combos"`
	Auto     bool    `json:"auto"`  // the mod picks this key itself
	Scope    string  `json:"scope"` // global: always listening, context: only while the mod is in use, game: a game control
	Off      string  `json:"off,omitempty"`
	Note     string  `json:"note,omitempty"`
	Fixed    string  `json:"fixed,omitempty"` // why it can't be changed here
	Codec    string  `json:"codec,omitempty"`
	Raw      string  `json:"raw"`
	Present  bool    `json:"present"`
	File     string  `json:"file,omitempty"`
	Original string  `json:"original,omitempty"` // the key before this tool first changed it
	Changed  bool    `json:"changed"`
	loc      Loc
}

// Place is one location the tool uses, as the first screen shows it.
type Place struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Path  string `json:"path"`
	Help  string `json:"help"`
	Own   bool   `json:"own"` // picked by the person, not found
	OK    bool   `json:"ok"`
}

type Install struct {
	Places   []Place
	Root     string // folder of the launcher program
	Exe      string
	Bindings string
	DataDir  string
	Settings string
	Mods     []string // folders that hold plugins, the active one first
	MfgOff   bool
}

func exists(p string) bool { _, e := os.Stat(p); return e == nil }
func isDir(p string) bool  { s, e := os.Stat(p); return e == nil && s.IsDir() }
func read(p string) []byte { b, _ := os.ReadFile(p); return b }

var runners = []string{"vodka.exe", "victory.exe", "larp.exe"}

func runnerIn(d string) string {
	for _, r := range runners {
		if exists(filepath.Join(d, r)) {
			return r
		}
	}
	return ""
}

type vodkaCfg struct {
	Paths  struct{ GameDir, LarpExe, DataDir, Bindings, ModsDir string }
	Launch struct{ UseMfgUnlocker bool }
}

func vodkaConfig() vodkaCfg {
	var c vodkaCfg
	json.Unmarshal(read(filepath.Join(os.Getenv("APPDATA"), "app.skuza.vodka", "launcher-config.json")), &c)
	return c
}

// findRoots looks where the launchers and mod managers wrote down their folders, next to this program, and in the usual places.
func findRoots(saved string) []string {
	var out []string
	seen := map[string]bool{}
	add := func(d string) {
		if d == "" {
			return
		}
		d = filepath.Clean(d)
		if k := strings.ToLower(d); !seen[k] && (runnerIn(d) != "" || isDir(filepath.Join(d, "mods"))) {
			seen[k] = true
			out = append(out, d)
		}
	}
	add(saved)
	if e := vodkaConfig().Paths.LarpExe; e != "" {
		add(filepath.Dir(e))
	}
	loc := os.Getenv("LOCALAPPDATA")
	var bbc struct {
		Root  string `json:"root"`
		Vodka string `json:"vodka_root"`
		Larp  string `json:"larp_root"`
	}
	json.Unmarshal(read(filepath.Join(loc, "bbc-mod-manager", "config.json")), &bbc)
	add(bbc.Root)
	add(bbc.Vodka)
	add(bbc.Larp)
	for _, l := range strings.Split(string(read(filepath.Join(loc, "Kerosene", "installs.txt"))), "\n") {
		if f := strings.Split(strings.TrimSpace(l), "|"); len(f) >= 3 {
			add(f[2])
		}
	}
	if x, err := os.Executable(); err == nil {
		d := filepath.Dir(x)
		for i := 0; i < 4; i++ {
			if runnerIn(d) != "" {
				add(d)
			}
			for _, s := range []string{"Vodka", "VODKA", "Larp", "Victory"} {
				if runnerIn(filepath.Join(d, s)) != "" {
					add(filepath.Join(d, s))
				}
			}
			d = filepath.Dir(d)
		}
	}
	for _, s := range []string{"VODKA", "victory"} {
		if isDir(filepath.Join(loc, s, "mods")) {
			add(filepath.Join(loc, s))
		}
	}
	return out
}

// searchPC looks through the first folders of every disk, and the person's own folders. It can take a while, so it only runs when asked.
func searchPC() []string { return searchIn(homeDir(), drives()) }

func searchIn(home string, disks []string) []string {
	var out []string
	seen := map[string]bool{}
	skip := map[string]bool{"windows": true, "programdata": true, "users": true, "node_modules": true, "appdata": true, "system volume information": true, "recovery": true}
	var walk func(d string, deep int)
	walk = func(d string, deep int) {
		if k := strings.ToLower(filepath.Clean(d)); seen[k] {
			return
		} else {
			seen[k] = true
		}
		if runnerIn(d) != "" {
			out = append(out, filepath.Clean(d))
		}
		if deep == 0 {
			return
		}
		es, _ := os.ReadDir(d)
		for _, e := range es {
			n := strings.ToLower(e.Name())
			if e.IsDir() && !skip[n] && n[0] != '$' && n[0] != '.' {
				walk(filepath.Join(d, e.Name()), deep-1)
			}
		}
	}
	if home != "" { // Desktop, Downloads, Documents, OneDrive...
		walk(home, 5)
	}
	for _, d := range disks {
		walk(d, 4)
	}
	return out
}

func homeDir() string { h, _ := os.UserHomeDir(); return h }

func openInstall(root string, own map[string]string) Install {
	in := Install{Root: root, Exe: runnerIn(root)}
	c := vodkaConfig()
	mods := filepath.Join(root, "mods")
	listed := ""
	if c.Paths.LarpExe != "" && samePath(filepath.Dir(c.Paths.LarpExe), root) {
		in.Bindings, in.DataDir, in.MfgOff = c.Paths.Bindings, c.Paths.DataDir, !c.Launch.UseMfgUnlocker
		// A mods folder of its own counts, unless it belongs to another copy of the launcher: that is an old setting.
		if m := c.Paths.ModsDir; m != "" && isDir(m) && !samePath(m, mods) && runnerIn(filepath.Dir(filepath.Clean(m))) == "" {
			listed = filepath.Clean(m)
		}
	}
	if in.Bindings == "" || !exists(in.Bindings) {
		in.Bindings = ""
		for _, p := range []string{filepath.Join(root, "bindings.ini"), filepath.Join(c.Paths.GameDir, "bindings.ini"), filepath.Join(filepath.Dir(root), "game", "bindings.ini")} {
			if exists(p) {
				in.Bindings = p
				break
			}
		}
	}
	if o := own["controls"]; o != "" {
		in.Bindings = filepath.Join(o, "bindings.ini")
	}
	if in.DataDir != "" {
		var newest int64
		m, _ := filepath.Glob(filepath.Join(in.DataDir, "*", "settings.ini"))
		for _, p := range m {
			if st, e := os.Stat(p); e == nil && st.ModTime().Unix() > newest {
				newest, in.Settings = st.ModTime().Unix(), p
			}
		}
	}
	if o := own["settings"]; o != "" {
		in.Settings = filepath.Join(o, "settings.ini")
	}
	add := func(d string) {
		if d != "" && isDir(d) {
			in.Mods = append(in.Mods, d)
		}
	}
	add(filepath.Join(root, "plugins"))
	switch {
	case own["mods"] != "":
		mods = own["mods"]
		add(mods)
	case listed != "":
		add(listed)
		add(mods)
		mods = listed
	default:
		add(mods)
	}
	place := func(key, label, path, help string, ok bool) {
		in.Places = append(in.Places, Place{key, label, path, help, own[key] != "", ok})
	}
	place("root", "Launcher", root, "The folder with vodka.exe, victory.exe or larp.exe in it.", in.Exe != "")
	place("mods", "Mods", mods, "Where your mods are. The launcher's plugins folder is always included.", isDir(mods))
	if in.Exe == "vodka.exe" {
		dir := func(p string) string {
			if p == "" {
				return ""
			}
			return filepath.Dir(p)
		}
		place("controls", "Game controls", dir(in.Bindings), "The folder with bindings.ini in it.", in.Bindings != "" && exists(in.Bindings))
		place("settings", "VODKA settings", dir(in.Settings), "The folder with VODKA's settings.ini in it.", in.Settings != "" && exists(in.Settings))
	}
	return in
}

func samePath(a, b string) bool { return strings.EqualFold(filepath.Clean(a), filepath.Clean(b)) }

// plugin finds the folder a plugin is really loaded from: the one with its .asi or .dll in it.
func (in Install) plugin(names ...string) string {
	for _, d := range in.Mods {
		for _, n := range names {
			if exists(filepath.Join(d, n)) {
				return d
			}
		}
	}
	return ""
}

// id names a key by its full place, so the same mod in two launchers is never mixed up.
func (l Loc) id() string {
	return strings.ToLower(strings.Join([]string{l.File, l.Kind, l.Section, l.Key, strconv.Itoa(l.Index)}, "|"))
}

type scanner struct {
	in    Install
	list  []*Binding
	cache map[string][]byte
	done  map[string]bool // files handled by name
}

func (s *scanner) bytes(p string) []byte {
	b, ok := s.cache[p]
	if !ok {
		b = read(p)
		s.cache[p] = b
	}
	return b
}

func (s *scanner) get(p, sec, key string) string {
	v, _, _ := getRaw(s.bytes(p), Loc{Kind: "ini", Section: sec, Key: key})
	return v
}

type row struct {
	key, action string
	scope       string
	def         int // key used while the file doesn't say
}

// put adds one changeable key.
func (s *scanner) put(b Binding, l Loc, codec string, def []Combo) *Binding {
	c := codecs[codec]
	raw, ok, err := getRaw(s.bytes(l.File), l)
	b.loc, b.Codec, b.Raw, b.Present, b.File = l, codec, raw, ok, l.File
	b.ID = l.id()
	if err != nil {
		b.Fixed = err.Error()
	} else if !ok || norm(raw) == "auto" || norm(raw) == "default" {
		b.Combos, b.Auto = def, true
	} else if cs, good := c.parse(raw); good {
		b.Combos = cs
	} else {
		b.Fixed = fmt.Sprintf("The file says %q, which this tool doesn't recognize.", raw)
	}
	s.list = append(s.list, &b)
	return &b
}

func (s *scanner) fixed(b Binding, why string, cs ...Combo) {
	b.Combos, b.Fixed = cs, why
	b.ID = strings.ToLower("fixed|" + b.Mod + "|" + b.Action)
	s.list = append(s.list, &b)
}

func vk(k ...int) []Combo {
	var o []Combo
	for _, v := range k {
		if v != 0 {
			o = append(o, Combo{0, v})
		}
	}
	return o
}

const (
	builtIn = "Built into the mod's program file, so it can't be changed."
	emuKey  = "Built into VODKA, so it can't be changed."
)

func scan(in Install) []*Binding {
	s := &scanner{in: in, cache: map[string][]byte{}, done: map[string]bool{}}
	s.vodka()
	s.kerosene()
	s.vice()
	s.scripts()
	s.bbc()
	s.detect()
	return s.list
}

func (s *scanner) vodka() {
	in := s.in
	if in.Exe == "vodka.exe" {
		set := in.Settings
		if set != "" && !exists(set) {
			set = ""
		}
		b := Binding{Mod: "VODKA", Loader: "VODKA", Scope: "global"}
		row := func(a, key, codec string, def int, why string) {
			b.Action = a
			if set == "" {
				s.fixed(b, why, vk(def)...)
				return
			}
			s.put(b, Loc{File: set, Kind: "ini", Section: "picture", Key: key}, codec, vk(def))
		}
		no := "VODKA's settings file wasn't found. Start the game once, then scan again."
		row("Settings menu", "menu_key", "vodkaMenu", 121, no)
		row("Performance overlay", "panel_key", "vodkaPanel", 120, no)
		if set != "" {
			if norm(s.get(set, "picture", "first_person")) == "off" {
				b.Off = "First-person view is off in VODKA"
			}
			b.Note = "VODKA only allows F7 or no key here."
		}
		row("Switch first-person view", "first_person_key", "vodkaFP", 118, no)
		b.Off, b.Note = "", ""
		for _, f := range []struct {
			a string
			k int
		}{{"On-foot controls", 116}, {"Lock or free the cursor", 117}, {"Camera auto-center", 119}, {"Aim sensitivity down", 219}, {"Aim sensitivity up", 221}} {
			b.Action = f.a
			s.fixed(b, emuKey, vk(f.k)...)
		}
		b.Action = "Dismiss performance alerts"
		b.Scope = "context"
		s.fixed(b, emuKey, vk(122)...)
	}
	if in.Bindings == "" || !exists(in.Bindings) {
		return
	}
	one := map[string]bool{}
	for _, k := range strings.Split("Headlights QuickThrow SwitchShoulder Dive VehicleAim Horn Handbrake AircraftYawLeft AircraftYawRight AircraftFire AircraftGear RightStickMouse", " ") {
		one[k] = true
	}
	for _, r := range [][2]string{{"MoveUp", "Move forward"}, {"MoveDown", "Move back"}, {"MoveLeft", "Move left"}, {"MoveRight", "Move right"}, {"Sprint", "Sprint"}, {"Walk", "Walk slowly"},
		{"RT", "RT: shoot, accelerate"}, {"LT", "LT: aim, brake"}, {"A", "A button"}, {"B", "B button"}, {"X", "X button"}, {"Y", "Y button"}, {"LB", "LB button"}, {"RB", "RB button"},
		{"LS", "Left stick click"}, {"RS", "Right stick click"}, {"Menu", "Menu button"}, {"View", "View button"}, {"DpadUp", "D-pad up"}, {"DpadDown", "D-pad down"}, {"DpadLeft", "D-pad left"}, {"DpadRight", "D-pad right"},
		{"LookUp", "Look up"}, {"LookDown", "Look down"}, {"LookLeft", "Look left"}, {"LookRight", "Look right"}, {"Headlights", "Headlights"}, {"QuickThrow", "Quick throw"}, {"SwitchShoulder", "Switch shoulder"},
		{"Dive", "Dive"}, {"VehicleAim", "Aim from a vehicle"}, {"Horn", "Horn"}, {"Handbrake", "Handbrake"}, {"Focus", "Focus"}, {"RightStickMouse", "Mouse as right stick"},
		{"AircraftYawLeft", "Aircraft: yaw left"}, {"AircraftYawRight", "Aircraft: yaw right"}, {"AircraftRollLeft", "Aircraft: roll left"}, {"AircraftRollRight", "Aircraft: roll right"},
		{"AircraftPitchForward", "Aircraft: pitch forward"}, {"AircraftPitchBack", "Aircraft: pitch back"}, {"AircraftFire", "Aircraft: fire"}, {"AircraftGear", "Aircraft: landing gear"}} {
		l := Loc{File: in.Bindings, Kind: "ini", Key: r[0]}
		if _, ok, _ := getRaw(s.bytes(in.Bindings), l); !ok {
			continue
		}
		c := "bindings"
		if one[r[0]] {
			c = "bindings1"
		}
		s.put(Binding{Mod: "Game controls", Loader: "VODKA", Action: r[1], Scope: "game"}, l, c, nil)
	}
}

func (s *scanner) kerosene() {
	d := s.in.plugin("Kerosene.asi")
	if d == "" {
		return
	}
	f := filepath.Join(d, "Kerosene", "settings.ini")
	if !exists(f) {
		return
	}
	auto := map[string]int{"menu_key": 115, "clean_key": 114, "ghost_key": 113, "noclip_key": 122, "first_person_key": 123, "spooner_key": 112, "favorite_row_key": 187}
	key, menu := "kerosene", "keroseneMenu"
	switch s.in.Exe {
	case "victory.exe":
		auto = map[string]int{"menu_key": 118, "clean_key": 119, "ghost_key": 120, "noclip_key": 122, "first_person_key": 116, "spooner_key": 117, "favorite_row_key": 187}
		key, menu = "keroseneAny", "keroseneAnyMenu"
	case "larp.exe":
		auto["ghost_key"], auto["spooner_key"] = 112, 36
		key, menu = "keroseneAny", "keroseneAnyMenu"
	}
	for _, r := range []row{{"menu_key", "Open the menu", "global", 0}, {"clean_key", "Clean recording mode", "global", 0}, {"ghost_key", "Ghost observer", "global", 0}, {"noclip_key", "Noclip", "global", 0},
		{"first_person_key", "First person", "global", 0}, {"waypoint_key", "Teleport to waypoint", "global", 0}, {"undo_teleport_key", "Undo last teleport", "global", 0}, {"auto_drive_key", "Auto drive to waypoint", "global", 0},
		{"vehicle_jump_key", "Vehicle jump", "global", 0}, {"restore_character_key", "Restore original character", "global", 0}, {"spooner_key", "Spooner mode", "global", 0}, {"search_key", "Search all", "global", 0},
		{"favorites_key", "Favorites", "global", 0}, {"favorite_row_key", "Add or remove favorite", "context", 0}} {
		c := key
		if r.key == "menu_key" {
			c = menu
		}
		s.put(Binding{Mod: "Kerosene", Loader: "Vice", Action: r.action, Scope: r.scope}, Loc{File: f, Kind: "ini", Key: r.key}, c, vk(auto[r.key]))
	}
	for i := 1; i <= 200; i++ {
		l := Loc{File: f, Kind: "ini", Key: "keybind." + strconv.Itoa(i)}
		v, ok, _ := getRaw(s.bytes(f), l)
		if !ok {
			continue
		}
		name := "Key binding " + strconv.Itoa(i)
		if p := strings.Split(v, "|"); len(p) >= 6 {
			name = p[4] + ": " + p[5]
		}
		l.Field = true
		s.put(Binding{Mod: "Kerosene", Loader: "Vice", Action: name, Scope: "global"}, l, "keroseneBind", nil)
	}
}

func (s *scanner) vice() {
	in := s.in
	V := func(mod, action, scope string) Binding {
		return Binding{Mod: mod, Loader: "Vice", Action: action, Scope: scope}
	}
	// ViceHook keeps its key beside its DLL
	for _, d := range append([]string{in.Root}, in.Mods...) {
		if exists(filepath.Join(d, "ViceHook.dll")) {
			l := Loc{File: filepath.Join(d, "ViceHook.ini"), Kind: "ini", Section: "keys", Key: "reload_key", Create: true}
			s.put(V("ViceHook", "Reload plugins", "global"), l, "vicehook", vk(45))
			break
		}
	}
	if d := in.plugin("vise-menu.asi"); d != "" {
		f := filepath.Join(d, "vise-menu-settings.json")
		n := 0
		for _, r := range []row{{"toggle_vk", "Open the menu", "global", 45}, {"noclip_hotkey_vk", "Noclip", "global", 0}, {"freecam_hotkey_vk", "Freecam", "global", 0}, {"waypoint_tp_hotkey_vk", "Teleport to waypoint", "global", 0},
			{"heal_hotkey_vk", "Heal and repair", "global", 0}, {"firstperson_hotkey_vk", "First person", "global", 0}} {
			l := Loc{File: f, Kind: "jsonnum", Key: r.key}
			if _, ok, _ := getRaw(s.bytes(f), l); ok {
				s.put(V("VISE Menu", r.action, r.scope), l, "vkdec", nil)
				n++
			}
		}
		if n == 0 {
			s.fixed(V("VISE Menu", "Open the menu", "global"), "VISE hasn't saved its settings yet. Change the key once in its own menu, then scan again.", vk(45)...)
		}
	}
	if in.plugin("vise-mnk.asi") != "" {
		s.fixed(V("VISE Mouse & Keyboard", "Mouse look lock", "global"), builtIn, vk(113)...)
	}
	if d := in.plugin("modmee.asi"); d != "" {
		f := filepath.Join(d, "modmee.ini")
		if exists(f) {
			s.put(V("Modmee Character Editor", "Open the editor", "global"), Loc{File: f, Kind: "ini", Key: "editor_key"}, "modmee", vk(116))
		}
	}
	if d := in.plugin("ProneRestored.asi"); d != "" {
		f := filepath.Join(d, "ProneRestored.ini")
		if exists(f) {
			b := V("Prone Restored", "Pistol aim style", "context")
			s.put(b, Loc{File: f, Kind: "ini", Section: "Experimental", Key: "HandgunStyle"}, "vkhex", nil)
		}
		s.done[strings.ToLower(f)] = true
	}
	if d := in.plugin("GoreVI.asi"); d != "" {
		f := filepath.Join(d, "GoreVI.ini")
		for _, r := range []row{{"StopKey", "Emergency stop", "global", 122}, {"ReloadKey", "Reload settings", "global", 0}, {"ChunkProbeKey", "Floor probe (testing)", "global", 0}} {
			b := V("Gore VI", r.action, r.scope)
			if !exists(f) {
				b.Note = "Gore VI is running on its defaults. Changing this makes a small GoreVI.ini next to the mod."
			}
			s.put(b, Loc{File: f, Kind: "ini", Section: "Controls", Key: r.key, Create: true}, "vkdec", vk(r.def))
		}
		for _, m := range in.Mods {
			s.done[strings.ToLower(filepath.Join(m, "GoreVI.ini"))] = true
		}
	}
	if d := in.plugin("BrutalFistfightsVI.asi"); d != "" {
		off := ""
		if s.get(filepath.Join(d, "BrutalFistfightsVI.ini"), "General", "Enabled") == "0" {
			off = "Switched off in its own settings"
		}
		for _, r := range []row{{"", "Lock on", "global", 119}, {"", "Emergency stop", "global", 120}, {"", "Reload settings", "global", 121}, {"", "Mark a test stage", "global", 117}} {
			b := V("Brutal Fistfights VI", r.action, r.scope)
			b.Off = off
			s.fixed(b, builtIn, vk(r.def)...)
		}
	}
	if in.plugin("Speedometer.asi") != "" {
		s.fixed(V("Vice Speedometer", "Open its settings", "global"), "Change it in the game: Kerosene menu > Addons > Vice Speedometer > Change Keyboard Key. The key shown is its default.", vk(35)...)
	}
	if in.plugin("homestead.dll") != "" {
		s.fixed(V("Homestead", "Close the build menu", "context"), builtIn, vk(116)...)
	}
	// Menyoo works through a dxgi.dll beside the launcher
	if f := filepath.Join(in.Root, "menyooStuff", "menyooConfig.ini"); exists(f) {
		b := V("Menyoo", "Open the menu", "global")
		if !exists(filepath.Join(in.Root, "dxgi.dll")) {
			b.Off = "Menyoo isn't installed in this launcher any more"
		}
		s.put(b, Loc{File: f, Kind: "ini", Section: "settings", Key: "open_key"}, "vkdec", vk(118))
		s.done[strings.ToLower(f)] = true
	}
	if f := filepath.Join(in.Root, "RTX40MFG-UI.ini"); exists(f) {
		b := Binding{Mod: "RTX MFG Unlocker", Loader: "VODKA", Action: "Open its menu", Scope: "global"}
		if in.MfgOff {
			b.Off = "The unlocker is off in VODKA"
		}
		s.put(b, Loc{File: f, Kind: "ini", Section: "Overlay", Key: "ToggleKey"}, "vkdec", vk(36))
		s.done[strings.ToLower(f)] = true
	}
}

var supermanKeys = []row{{"menu", "Open its menu", "global", 77}, {"powers", "Powers on / off", "global", 80}, {"punch", "Punch / throw", "context", 1}, {"grab", "Grab / let go", "context", 2}, {"lock", "Lock on", "context", 4},
	{"heat", "Heat vision", "context", 49}, {"heat_next", "Laser type", "context", 51}, {"eyes", "Glowing eyes", "context", 50}, {"dive", "Smash / launch / dive", "context", 66}, {"fly", "Take off / drop", "context", 32},
	{"up", "Fly up", "context", 32}, {"down", "Fly down", "context", 17}, {"fast", "Fast flight", "context", 16}, {"freelook", "Freelook", "context", 90}, {"w", "Forward", "context", 87}, {"s", "Back", "context", 83}, {"a", "Left", "context", 65}, {"d", "Right", "context", 68}}

// what the key checks in well-known scripts do, in the order they come in the file
var scriptNames = map[string]struct {
	mod  string
	rows []row
}{
	"web_swing.luau": {"Spider-Man Web Shooters", []row{{"", "Web shooters on / off", "global", 0}, {"", "Swing camera", "global", 0}, {"", "Jump off while skidding", "context", 0}}},
	"the_big_w.luau": {"The Big W", []row{{"", "Sip your drink", "context", 0}, {"", "Throw the glass", "context", 0}, {"", "Put the drink down", "context", 0}}},
}

func (s *scanner) scripts() {
	root := s.in.Root
	data := filepath.Join(root, "scripts", ".data")
	if exists(filepath.Join(root, "packages", "superman", "scripts", "main.luau")) {
		f := filepath.Join(data, "superman.json")
		for _, r := range supermanKeys {
			b := Binding{Mod: "Superman", Loader: "Vice", Action: r.action, Scope: r.scope}
			if exists(f) {
				s.put(b, Loc{File: f, Kind: "storebind", Key: r.key}, "superman", vk(r.def))
			} else {
				s.fixed(b, "Start the game once with this mod, then scan again.", vk(r.def)...)
			}
		}
	}
	if exists(filepath.Join(root, "scripts", "agiis_euphoria.luau")) {
		f := filepath.Join(data, "agiis_euphoria.json")
		b := Binding{Mod: "Agii's Euphoria", Loader: "Vice", Action: "Open its menu", Scope: "global"}
		l := Loc{File: f, Kind: "cfgstr", Key: "menu_vk"}
		if _, ok, _ := getRaw(s.bytes(f), l); ok {
			s.put(b, l, "euphoria", nil)
		} else {
			s.fixed(b, "Start the game once with this mod, then scan again.", vk(112)...)
		}
		b.Action = "Mod on / off"
		s.fixed(b, builtIn, Combo{modCtrl | modShift, 82})
		b.Action = "Run a test"
		s.fixed(b, builtIn, Combo{modCtrl | modShift, 84})
	}
	files, _ := filepath.Glob(filepath.Join(root, "scripts", "*.luau"))
	pk, _ := filepath.Glob(filepath.Join(root, "packages", "*", "scripts", "*.luau"))
	for _, f := range append(files, pk...) {
		base := filepath.Base(f)
		if base == "agiis_euphoria.luau" || strings.Contains(filepath.ToSlash(f), "/packages/superman/") {
			continue
		}
		txt := s.bytes(f)
		known := scriptNames[base]
		for i, h := range luauHits(txt) {
			b := Binding{Mod: known.mod, Loader: "Vice", Scope: "context", Note: "The mod's own on-screen text may still name the old key. Reinstalling or updating the mod puts its key back."}
			if i < len(known.rows) {
				b.Action, b.Scope = known.rows[i].action, known.rows[i].scope
			} else {
				b.Action = fmt.Sprintf("Key used on line %d of %s", strings.Count(string(txt[:h[0]]), "\n")+1, base)
			}
			if b.Mod == "" {
				b.Mod = pretty(strings.TrimSuffix(base, ".luau"))
			}
			s.put(b, Loc{File: f, Kind: "luau", Index: i}, "luau", nil)
		}
	}
}

func (s *scanner) bbc() {
	in := s.in
	mods := filepath.Join(in.Root, "mods.ini")
	if !exists(filepath.Join(in.Root, "bbc_mods.dll")) && in.plugin("BBCVIHook.dll") == "" {
		return
	}
	off := func(k string) string {
		if s.get(mods, "", k) == "0" {
			return "Switched off in Pause menu > Mod Settings"
		}
		return ""
	}
	if f := filepath.Join(in.Root, "intimacy-keys.ini"); exists(f) {
		o := off("intimacy.enabled")
		for _, r := range []row{{"open_modal", "Open the menu", "global", 0}, {"quick_start", "Quick start", "global", 0}, {"end_scene", "End scene", "context", 0}, {"spend_time", "Spend time", "context", 0}, {"send_home", "Send home", "context", 0},
			{"next_stage", "Next stage", "context", 0}, {"prev_stage", "Previous stage", "context", 0}, {"next_pack", "Next pack", "context", 0}, {"prev_pack", "Previous pack", "context", 0}, {"speed_up", "Speed up", "context", 0}, {"speed_down", "Speed down", "context", 0},
			{"cycle_camera", "Cycle camera", "context", 0}, {"cycle_outfit", "Cycle outfit", "context", 0}, {"climax", "Finish", "context", 0}, {"kb_move_mod", "Move modifier", "context", 0},
			{"cam_yaw_left", "Camera left", "context", 0}, {"cam_yaw_right", "Camera right", "context", 0}, {"cam_pitch_up", "Camera up", "context", 0}, {"cam_pitch_down", "Camera down", "context", 0}, {"cam_zoom_in", "Camera zoom in", "context", 0}, {"cam_zoom_out", "Camera zoom out", "context", 0},
			{"erect_up", "Adjust up", "context", 0}, {"erect_down", "Adjust down", "context", 0}, {"nudge_target", "Nudge: switch person", "context", 0}, {"nudge_left", "Nudge left", "context", 0}, {"nudge_right", "Nudge right", "context", 0},
			{"nudge_forward", "Nudge forward", "context", 0}, {"nudge_back", "Nudge back", "context", 0}, {"nudge_down", "Nudge down", "context", 0}, {"nudge_up", "Nudge up", "context", 0}, {"nudge_rot_left", "Turn left", "context", 0}, {"nudge_rot_right", "Turn right", "context", 0}, {"nudge_reset", "Reset position", "context", 0}} {
			l := Loc{File: f, Kind: "ini", Key: r.key}
			if _, ok, _ := getRaw(s.bytes(f), l); ok {
				s.put(Binding{Mod: "Intimacy", Loader: "BBC", Action: r.action, Scope: r.scope, Off: o}, l, "visf", nil)
			}
		}
		s.done[strings.ToLower(f)] = true
	}
	if in.plugin("custom_radio.dll") != "" {
		b := Binding{Mod: "Custom Radio", Loader: "BBC", Scope: "global", Off: off("custom_radio.on")}
		for _, r := range []row{{"", "Play / pause", "", 117}, {"", "Next track", "", 33}, {"", "Previous track", "", 34}, {"", "Volume up", "", 36}, {"", "Volume down", "", 35}, {"", "Previous station", "", 219}, {"", "Next station", "", 221}} {
			b.Action = r.action
			s.fixed(b, builtIn, vk(r.def)...)
		}
	}
	if s.get(mods, "", "first_person.enabled") != "" {
		s.fixed(Binding{Mod: "BBC First Person", Loader: "BBC", Action: "Switch view", Scope: "global", Off: off("first_person.enabled")}, builtIn, vk(115)...)
	}
}

var reKeyish = regexp.MustCompile(`(?i)(key|hotkey)$`)

// detect picks up mods this tool wasn't told about: an .ini next to a plugin, with settings that end in "key" and hold a key.
func (s *scanner) detect() {
	known := map[string]bool{"modmee.ini": true, "vicehook.ini": true, "brutalfistfightsvi.ini": true}
	for _, d := range s.in.Mods {
		m, _ := filepath.Glob(filepath.Join(d, "*.ini"))
		sort.Strings(m)
		for _, f := range m {
			base := strings.ToLower(filepath.Base(f))
			stem := strings.TrimSuffix(filepath.Base(f), filepath.Ext(f))
			if s.done[strings.ToLower(f)] || known[base] || (!exists(filepath.Join(d, stem+".asi")) && !exists(filepath.Join(d, stem+".dll"))) {
				continue
			}
			sec := ""
			for _, ln := range strings.Split(string(s.bytes(f)), "\n") {
				t := strings.TrimSpace(ln)
				if strings.HasPrefix(t, "[") && strings.Contains(t, "]") {
					sec = t[1:strings.Index(t, "]")]
					continue
				}
				k, v, ok := strings.Cut(t, "=")
				k, v = strings.TrimSpace(k), strings.TrimSpace(v)
				if !ok || t[0] == ';' || t[0] == '#' || !reKeyish.MatchString(k) {
					continue
				}
				c := "vkname"
				if n, e := strconv.Atoi(v); e == nil {
					c = "vkdec"
					if n != 0 && n < 8 {
						continue // more likely a switch than a key
					}
				} else if strings.HasPrefix(norm(v), "0x") {
					c = "vkhex"
				}
				if _, good := codecs[c].parse(v); !good || v == "" {
					continue
				}
				s.put(Binding{Mod: pretty(stem), Loader: "Vice", Action: pretty(k), Scope: "global", Note: "Found automatically in " + filepath.Base(f) + "."},
					Loc{File: f, Kind: "ini", Section: sec, Key: k}, c, nil)
			}
		}
	}
}

var reCamel = regexp.MustCompile(`([a-z0-9])([A-Z])`)

func pretty(s string) string {
	s = strings.TrimSpace(reCamel.ReplaceAllString(strings.ReplaceAll(s, "_", " "), "$1 $2"))
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
