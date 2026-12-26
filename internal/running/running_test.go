package running

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

var now = time.Date(2026, 12, 26, 13, 0, 0, 0, time.UTC)

// run builds a program that started some minutes ago. Tests on Linux cannot
// split a command line like Windows, so quotes are handled simply here.
func run(id, parent uint32, minutes int, name, command string) process {
	var args []string
	for i, part := range strings.Split(command, `"`) {
		if i%2 == 1 {
			args = append(args, part)
		} else {
			args = append(args, strings.Fields(part)...)
		}
	}
	return process{id: id, parent: parent, name: name, command: command, args: args, started: now.Add(-time.Duration(minutes) * time.Minute)}
}

func names(r Report) string {
	var list []string
	for _, s := range r.Scripts {
		list = append(list, s.Kind+":"+s.Name)
	}
	return strings.Join(list, ", ")
}

func TestDescribe(t *testing.T) {
	for _, c := range []struct {
		name, command string
		role          role
		label         string
	}{
		{"python.exe", `python train.py --key SECRET`, script, "train.py"},
		{"python3.12.exe", `python3.12 -u -X dev "C:\Dự án\xử lý ảnh.py"`, script, "xử lý ảnh.py"},
		{"pythonw.exe", `pythonw -m http.server 8000`, script, "http.server"},
		{"python.exe", `python -c "print('SECRET')"`, wrapper, ""},
		{"python.exe", `python`, interactive, ""},
		{"node.exe", `"C:\Program Files\nodejs\node.exe" "C:\Program Files\nodejs\node_modules\npm\bin\npm-cli.js" run dev`, script, "npm run dev"},
		{"node.exe", `node "C:\Program Files\nodejs\node_modules\npm\bin\npx-cli.js" -y wrangler deploy --token SECRET`, script, "npx wrangler"},
		{"node.exe", `node C:\web\node_modules\.bin\..\vite\bin\vite.js`, script, "vite"},
		{"node.exe", `node C:\Users\An\AppData\Roaming\npm\node_modules\@anthropic-ai\claude-code\cli.js`, script, "claude-code"},
		{"node.exe", `node --require ./hook.js server.js`, script, "server.js"},
		{"cmd.exe", `C:\WINDOWS\system32\cmd.exe /c ""D:\Sao luu\backup anh.bat" "`, script, "backup anh.bat"},
		{"cmd.exe", `cmd.exe /d /s /c "npm.cmd run dev"`, wrapper, ""},
		{"cmd.exe", `"C:\WINDOWS\system32\cmd.exe"`, interactive, ""},
		{"cmd.exe", `cmd /k run.bat`, interactive, ""},
		{"powershell.exe", `powershell -ExecutionPolicy Bypass -File "D:\job\Sync.ps1" -Password SECRET`, script, "Sync.ps1"},
		{"powershell.exe", `powershell -NoProfile -Command "Start-Sleep 5"`, wrapper, ""},
		{"pwsh.exe", `pwsh -noexit -command "try { . C:\x\shellIntegration.ps1 } catch {}"`, interactive, ""},
		{"powershell.exe", `powershell`, interactive, ""},
		{"wscript.exe", `wscript //B D:\tools\nhac.vbs`, script, "nhac.vbs"},
		{"java.exe", `java -Xmx2G -jar C:\mc\server.jar nogui`, script, "server.jar"},
		{"java.exe", `java -cp lib.jar com.example.Main`, script, "Main"},
		{"bash.exe", `bash --login -i`, interactive, ""},
		{"bash.exe", `bash deploy.sh`, script, "deploy.sh"},
		{"deno.exe", `deno run --allow-net main.ts`, script, "main.ts"},
		{"AutoHotkey64.exe", `AutoHotkey64.exe D:\phim.ahk`, script, "phim.ahk"},
		{"ffmpeg.exe", ``, other, ""},
		{"python.exe", ``, wrapper, ""}, // not readable
		{"cmd.exe", ``, interactive, ""},
	} {
		if role, label := describe(run(1, 0, 0, c.name, c.command)); role != c.role || label != c.label {
			t.Errorf("%s: %d %q", c.command, role, label)
		}
	}
}

func TestOnlyWhatAPersonStartedIsShown(t *testing.T) {
	const self = 900
	npm := `"C:\Program Files\nodejs\node.exe" "C:\Program Files\nodejs\node_modules\npm\bin\npm-cli.js" run dev`
	processes := []process{
		run(10, 0, 600, "explorer.exe", ""),
		run(20, 10, 300, "WindowsTerminal.exe", ""), run(21, 20, 300, "OpenConsole.exe", ""),
		run(22, 20, 300, "powershell.exe", "powershell"), run(23, 22, 120, "node.exe", npm),
		run(24, 23, 120, "cmd.exe", `cmd /d /s /c vite`), run(25, 24, 120, "node.exe", `node node_modules\vite\bin\vite.js`),
		run(26, 25, 119, "esbuild.exe", ""), // a part of vite
		run(30, 20, 90, "cmd.exe", "cmd"), run(31, 30, 45, "ffmpeg.exe", ""), run(32, 30, 90, "conhost.exe", ""),
		run(40, 5, 30, "python.exe", `python D:\job\nightly.py`), // by the Task Scheduler of another session
		run(50, 10, 200, "Code.exe", ""), run(51, 50, 200, "pwsh.exe", `pwsh -noexit -command x`), run(52, 51, 10, "python.exe", `python train.py`),
		run(53, 50, 200, "python.exe", `python C:\Users\An\.vscode\extensions\ms-python\server.py`), // a helper
		run(60, 10, 100, "claude.exe", ""), run(61, 60, 100, "cmd.exe", `cmd /c npx -y some-mcp`), run(62, 61, 100, "node.exe", `node some-mcp\index.js`), // a helper
		run(70, 10, 500, "node.exe", `"C:\Program Files\Adobe\node.exe" "C:\Program Files\Adobe\js\main.js"`), // a helper
		run(80, 10, 5, "cmd.exe", `cmd /c ""D:\backup.bat" "`), run(81, 80, 5, "robocopy.exe", ""),
		run(self, 10, 700, "StatHop.exe", ""), run(901, self, 1, "node.exe", `node usage.js`),
		run(90, 10, 60, "pycharm64.exe", ""), run(91, 90, 2, "python.exe", `python bot.py`),
		run(95, 22, 3, "notepad.exe", ""), // a window, though it came from a terminal
	}
	windows := []window{
		{20, "npm run dev", "CASCADIA_HOSTING_WINDOW_CLASS"}, {50, "● main.go - web - Visual Studio Code", "Chrome_WidgetWin_1"}, {50, "docs - Visual Studio Code", "Chrome_WidgetWin_1"},
		{95, "*mật khẩu.txt - Notepad", "Notepad"}, {10, "Tải xuống", "CabinetWClass"}, {self, "StatHop", "x"}, {90, "bot – bot.py", "SunAwtFrame"}, {30, "cmd", "ConsoleWindowClass"},
	}
	r := analyze(processes, windows, self, now)
	want := "Node.js:npm run dev, :ffmpeg, Python:nightly.py, Python:train.py, Command Prompt:backup.bat, Python:bot.py"
	if got := names(r); got != want {
		t.Errorf("scripts:\n%s\n%s", got, want)
	}
	if r.Scripts[0].Seconds != 7200 {
		t.Error(r.Scripts[0])
	}
	data, _ := json.Marshal(r.Apps)
	if got, want := string(data), `[{"name":"Code","windows":2,"unsaved":true},{"name":"notepad","windows":1,"unsaved":true},{"name":"pycharm64","windows":1}]`; got != want {
		t.Error(got)
	}
	if all, _ := json.Marshal(r); strings.Contains(string(all), "mật khẩu") || strings.Contains(string(all), "D:") {
		t.Error("a title or a path was reported")
	}
	private := r.Private()
	if names(private) != "Node.js:, :ffmpeg, Python:, Python:, Command Prompt:, Python:" || names(r) != want {
		t.Error(names(private))
	}
}

func TestACommandWithoutANameIsShownOnce(t *testing.T) {
	r := analyze([]process{
		run(1, 0, 9, "explorer.exe", ""), run(2, 1, 9, "powershell.exe", "powershell"),
		run(3, 2, 9, "cmd.exe", "cmd /c longtask"), run(4, 3, 8, "powershell.exe", `powershell -Command "Start-Sleep 900"`),
	}, nil, 99, now)
	if got := names(r); got != "PowerShell:" {
		t.Error(got)
	}
}

// Windows gives the number of an ended program to a new one.
func TestAReusedParentIsNotTheParent(t *testing.T) {
	r := analyze([]process{run(7, 1, 5, "claude.exe", ""), run(8, 7, 50, "python.exe", "python old.py")}, nil, 99, now)
	if got := names(r); got != "Python:old.py" {
		t.Error(got)
	}
}

func TestAScriptWithAWindowIsNotListedTwice(t *testing.T) {
	r := analyze([]process{run(1, 0, 9, "explorer.exe", ""), run(2, 1, 9, "pythonw.exe", "pythonw app.pyw")}, []window{{2, "My tool", "TkTopLevel"}}, 99, now)
	if len(r.Apps) != 0 || names(r) != "Python:app.pyw" {
		t.Errorf("%+v", r)
	}
}

func TestLongListsAreCounted(t *testing.T) {
	processes := []process{run(1, 0, 9, "explorer.exe", "")}
	for i := range uint32(35) {
		processes = append(processes, run(10+i, 1, int(i), "python.exe", "python job.py"))
	}
	if r := analyze(processes, nil, 99, now); len(r.Scripts) != most || r.MoreScripts != 5 {
		t.Error(len(r.Scripts), r.MoreScripts)
	}
}

func TestUnsaved(t *testing.T) {
	for title, want := range map[string]bool{
		"*Untitled - Notepad": true, "● main.go - Code": true, "logo.psd @ 50% (RGB/8) *": true, "bai.txt* - Editor": true, "bai.txt • - Zed": false,
		"notes.txt - Notepad": false, "5 * 3 = 15 - Google Search": false,
	} {
		if unsaved.MatchString(title) != want {
			t.Error(title)
		}
	}
}
