// Package running tells which apps and scripts a person has open, so that a
// phone can show them before it shuts the PC down. It never reports window
// titles or command lines, which can hold private text and passwords.
package running

import (
	"cmp"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
)

// App is a program with at least one window.
type App struct {
	Name    string `json:"name"`
	Windows int    `json:"windows"`
	// Unsaved is set when a title has the usual mark of a changed document.
	// Many programs show no such mark.
	Unsaved bool `json:"unsaved,omitempty"`
}

// Script is a script, or a command that was started in a terminal.
type Script struct {
	ID      string `json:"id,omitempty"` // the same until the script ends
	Name    string `json:"name,omitempty"`
	Kind    string `json:"kind,omitempty"` // the interpreter, such as Python
	Seconds int64  `json:"seconds,omitempty"`
}

type Report struct {
	Apps    []App    `json:"apps"`
	Scripts []Script `json:"scripts"`
	// MoreApps and MoreScripts count what the lists leave out.
	MoreApps    int `json:"moreApps,omitempty"`
	MoreScripts int `json:"moreScripts,omitempty"`
	rest        []Script
}

const most = 30

// whole returns every script. The list of a report ends after some.
func (r Report) whole() []Script { return append(slices.Clone(r.Scripts), r.rest...) }

// Private returns the report without the names of scripts.
func (r Report) Private() Report {
	r.Scripts = slices.Clone(r.Scripts)
	for i := range r.Scripts {
		if r.Scripts[i].Kind != "" {
			r.Scripts[i].Name = ""
		}
	}
	return r
}

type process struct {
	id, parent uint32
	name       string // the file name of the program
	title      string // its name for people
	command    string // only for interpreters
	args       []string
	started    time.Time
}

type window struct {
	process      uint32
	title, class string
}

func words(list string) map[string]bool {
	set := make(map[string]bool)
	for _, word := range strings.Fields(list) {
		set[word] = true
	}
	return set
}

var (
	kinds = map[string]string{
		"python": "Python", "pythonw": "Python", "py": "Python", "pyw": "Python", "node": "Node.js", "deno": "Deno", "bun": "Bun",
		"powershell": "PowerShell", "pwsh": "PowerShell", "cmd": "Command Prompt", "wscript": "Windows Script", "cscript": "Windows Script",
		"bash": "Bash", "sh": "Bash", "zsh": "Zsh", "fish": "Fish", "ruby": "Ruby", "perl": "Perl", "php": "PHP", "java": "Java", "javaw": "Java",
		"rscript": "R", "lua": "Lua", "autohotkey": "AutoHotkey",
	}
	terminals = words("windowsterminal openconsole conhost wt alacritty wezterm wezterm-gui mintty conemu conemu64 conemuc conemuc64 cmder tabby hyper warp putty")
	// Programs that start scripts for the person who uses them.
	starters = words("explorer svchost services taskhostw taskeng userinit pycharm pycharm64 idea idea64 webstorm webstorm64 goland goland64 rider rider64 " +
		"phpstorm phpstorm64 rubymine rubymine64 clion clion64 datagrip64 studio64 spyder thonny devenv eclipse rstudio")
	// Windows of the shell itself.
	shellWindows = words("explorer textinputhost shellexperiencehost startmenuexperiencehost searchhost searchapp lockapp systemsettings dwm sihost widgets")
	shells       = words("cmd powershell pwsh bash sh zsh fish")
	packagers    = words("npm npx pnpm yarn corepack")
)

func base(file string) string {
	return path.Base(strings.ReplaceAll(file, `\`, "/"))
}

// program is the file name without its ending, in lower case.
func program(name string) string {
	name = strings.TrimSuffix(strings.ToLower(base(name)), ".exe")
	if strings.HasPrefix(name, "autohotkey") {
		return "autohotkey"
	}
	if version := strings.TrimLeft(strings.TrimPrefix(name, "python"), "0123456789."); strings.HasPrefix(name, "python") && version == "" {
		return "python"
	}
	return name
}

// interpreter reports whether the command line of a program is worth reading.
func interpreter(name string) bool { return kinds[program(name)] != "" }

type role int

const (
	other       role = iota
	script           // runs a script with a name
	wrapper          // runs one command for somebody else, such as cmd /c
	interactive      // waits for a person to type
)

var batchFile = regexp.MustCompile(`(?i)([^\\/"<>|&]+)\.(?:bat|cmd)\b`)

// describe tells what an interpreter runs.
func describe(p process) (role, string) {
	name := program(p.name)
	if kinds[name] == "" {
		return other, ""
	}
	if p.command == "" && !shells[name] {
		return wrapper, "" // Windows did not tell. Its kind is still worth showing.
	}
	args := p.args
	if len(args) > 0 {
		args = args[1:]
	}
	if name == "cmd" {
		return describeCmd(p.command)
	}
	inline, value := map[string]bool{}, map[string]bool{}
	alone := interactive // without a script
	switch name {
	case "python", "pythonw", "py", "pyw":
		inline, value = words("-c"), words("-W -X")
	case "node", "bun", "deno":
		inline, value = words("-e --eval -p --print"), words("-r --require --import --loader --experimental-loader --env-file -C --conditions")
	case "powershell", "pwsh":
		return describePowerShell(args)
	case "bash", "sh", "zsh", "fish":
		inline, value = words("-c -lc -ic -lic"), words("-o --rcfile --init-file")
	case "ruby", "perl", "php", "rscript", "lua":
		inline = words("-e -r")
	case "java", "javaw":
		value, alone = words("-cp -classpath --class-path -p --module-path --add-modules"), wrapper
	case "wscript", "cscript", "autohotkey":
		alone = wrapper
	}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		next := ""
		if i+1 < len(args) {
			next = args[i+1]
		}
		switch {
		case inline[arg]:
			return wrapper, ""
		case value[arg]:
			i++
		case arg == "-m" && next != "" && kinds[name] == "Python":
			return script, clean(next)
		case (arg == "-jar" || arg == "-f") && next != "":
			return script, clean(base(next))
		case strings.HasPrefix(arg, "-") || (name == "wscript" || name == "cscript" || name == "autohotkey") && strings.HasPrefix(arg, "/"):
		case (name == "deno" || name == "bun") && (arg == "run" || arg == "x"):
		case name == "java" || name == "javaw":
			return script, clean(arg[strings.LastIndex(arg, ".")+1:]) // the main class
		default:
			return script, scriptName(arg, args[i+1:])
		}
	}
	return alone, ""
}

func describeCmd(command string) (role, string) {
	lower := strings.ToLower(command)
	// The first switch decides: /c ends after the command, /k stays open.
	at := strings.Index(lower, "/c")
	if stay := strings.Index(lower, "/k"); at < 0 || stay >= 0 && stay < at {
		return interactive, ""
	}
	if match := batchFile.FindStringSubmatch(command[at+2:]); match != nil && !packagers[strings.ToLower(strings.TrimSpace(match[1]))] {
		return script, clean(match[0])
	}
	return wrapper, ""
}

func describePowerShell(args []string) (role, string) {
	found, name := interactive, ""
	for i, arg := range args {
		lower := strings.ToLower(strings.TrimLeft(arg, "-/"))
		option := strings.HasPrefix(arg, "-") || strings.HasPrefix(arg, "/")
		switch {
		case option && strings.HasPrefix("noexit", lower) && len(lower) > 2:
			return interactive, ""
		case found != interactive:
		case option && (lower == "f" || lower == "file") && i+1 < len(args):
			found, name = script, clean(base(args[i+1]))
		case option && (lower == "c" || strings.HasPrefix("command", lower) && len(lower) > 2 || lower == "e" || lower == "ec" || lower == "enc" || strings.HasPrefix("encodedcommand", lower) && len(lower) > 2):
			found = wrapper
		case strings.HasSuffix(strings.ToLower(arg), ".ps1"):
			found, name = script, clean(base(arg))
		}
	}
	return found, name
}

var plainWord = regexp.MustCompile(`^[A-Za-z0-9@][A-Za-z0-9:_./@-]{0,39}$`)

// scriptName turns the path of a script into what a person typed: the name of
// the package for tools in node_modules, otherwise the name of the file.
func scriptName(file string, rest []string) string {
	file = path.Clean(strings.ReplaceAll(file, `\`, "/"))
	at := strings.LastIndex(file, "/node_modules/")
	if at < 0 {
		return clean(base(file))
	}
	parts := strings.Split(file[at+len("/node_modules/"):], "/")
	name := parts[0]
	if strings.HasPrefix(name, "@") && len(parts) > 1 {
		name = parts[1]
	}
	if tool := strings.TrimSuffix(strings.TrimSuffix(base(file), path.Ext(file)), "-cli"); packagers[tool] {
		name = tool
		for _, word := range rest {
			if strings.HasPrefix(word, "-") {
				continue
			}
			if !plainWord.MatchString(word) || strings.Count(name, " ") == 2 {
				break
			}
			name += " " + word
			if tool == "npx" {
				break
			}
		}
	}
	return clean(name)
}

func clean(name string) string {
	name = strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) {
			return ' '
		}
		return r
	}, name)), " ")
	if long := []rune(name); len(long) > 60 {
		return string(long[:59]) + "…"
	}
	return name
}

// installed matches scripts that belong to a program and not to a person.
var installed = regexp.MustCompile(`(?i)[\\/](program files( \(x86\))?|programdata|windows|windowsapps|appdata[\\/]local[\\/]programs|\.vscode[a-z-]*|\.cursor|\.antigravity)[\\/]`)

// ownScript is false for a script that an installed program brought along.
func ownScript(p process) bool {
	for _, arg := range p.args[min(1, len(p.args)):] {
		if installed.MatchString(arg) && !strings.Contains(strings.ToLower(arg), `\nodejs\`) {
			return false
		}
	}
	return true
}

// analyze picks what a person started from everything that runs.
func analyze(processes []process, windows []window, self uint32, now time.Time) Report {
	byID := make(map[uint32]process, len(processes))
	for _, p := range processes {
		byID[p.id] = p
	}
	parent := func(p process) (process, bool) {
		found, ok := byID[p.parent]
		// The number of a program that ended can belong to a newer one.
		if !ok || found.id == p.id || !found.started.IsZero() && !p.started.IsZero() && found.started.After(p.started) {
			return process{}, false
		}
		return found, true
	}
	windowed := make(map[uint32]bool)
	for _, w := range windows {
		if w.class != "ConsoleWindowClass" {
			windowed[w.process] = true
		}
	}
	// started climbs from a program to who started it. It returns whether a
	// person did, and the wrappers on the way.
	started := func(p process) (byPerson bool, wrappers []uint32) {
		what, _ := describe(p)
		for current, steps := p, 0; steps < 64; steps++ {
			above, ok := parent(current)
			if !ok {
				return what != other && ownScript(p), wrappers
			}
			if above.id == self {
				return false, nil
			}
			switch role, _ := describe(above); role {
			case interactive:
				return true, wrappers
			case script:
				return false, nil // a part of that script
			case wrapper:
				wrappers = append(wrappers, above.id)
			default:
				name := program(above.name)
				return what != other && (starters[name] || terminals[name]) && ownScript(p), wrappers
			}
			current = above
		}
		return false, nil
	}

	report := Report{Apps: []App{}, Scripts: []Script{}}
	covered, shown := make(map[uint32]bool), make(map[uint32]bool)
	add := func(p process, name string) {
		shown[p.id] = true
		s := Script{ID: p.key(), Name: name, Kind: kinds[program(p.name)]}
		if !p.started.IsZero() {
			s.Seconds = max(0, int64(now.Sub(p.started)/time.Second))
		}
		report.Scripts = append(report.Scripts, s)
	}
	for _, p := range processes {
		name := program(p.name)
		what, label := describe(p)
		if p.id == self || terminals[name] || what == interactive || what == wrapper || what == other && (windowed[p.id] || shellWindows[name]) {
			continue
		}
		if byPerson, wrappers := started(p); byPerson {
			for _, id := range wrappers {
				covered[id] = true
			}
			if what == other {
				label = clean(strings.TrimSuffix(base(p.name), ".exe"))
			}
			add(p, label)
		}
	}
	// A command without a name is shown when nothing that it started is.
	var bare []process
	for _, p := range processes {
		if what, _ := describe(p); what == wrapper && !covered[p.id] {
			if byPerson, wrappers := started(p); byPerson {
				bare = append(bare, p)
				for _, id := range wrappers {
					covered[id] = true
				}
			}
		}
	}
	for _, p := range bare {
		if !covered[p.id] {
			add(p, "")
		}
	}

	apps := make(map[string]*App)
	for _, w := range windows {
		p, ok := byID[w.process]
		name := program(p.name)
		if !ok || p.id == self || shown[p.id] || w.title == "" || w.class == "ConsoleWindowClass" || terminals[name] || shellWindows[name] {
			continue
		}
		label := clean(cmp.Or(p.title, strings.TrimSuffix(base(p.name), ".exe")))
		if name == "applicationframehost" { // the frame around every Store app
			parts := regexp.MustCompile(` [-–—] `).Split(w.title, -1)
			label = clean(parts[len(parts)-1])
		}
		if label == "" {
			continue
		}
		if apps[label] == nil {
			apps[label] = &App{Name: label}
		}
		apps[label].Windows++
		apps[label].Unsaved = apps[label].Unsaved || unsaved.MatchString(w.title)
	}
	for _, app := range apps {
		report.Apps = append(report.Apps, *app)
	}
	slices.SortFunc(report.Apps, func(a, b App) int {
		if a.Unsaved != b.Unsaved {
			if a.Unsaved {
				return -1
			}
			return 1
		}
		return cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	// What has run the longest is the hardest to do again.
	slices.SortStableFunc(report.Scripts, func(a, b Script) int { return cmp.Compare(b.Seconds, a.Seconds) })
	if extra := len(report.Apps) - most; extra > 0 {
		report.Apps, report.MoreApps = report.Apps[:most], extra
	}
	if extra := len(report.Scripts) - most; extra > 0 {
		report.Scripts, report.rest, report.MoreScripts = report.Scripts[:most:most], report.Scripts[most:], extra
	}
	return report
}

// unsaved matches the star or dot that editors put beside the name of a
// changed document: "*notes.txt - Notepad", "● main.go - Code", "a.psd @ 50% *".
var unsaved = regexp.MustCompile(`^\s*[*●•]\s*\S|\S\s?[*●](\s+[-–—|]\s|\s*$)`)
