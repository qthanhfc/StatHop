package running

import (
	"fmt"
	"testing"
)

func TestFinish(t *testing.T) {
	shell := run(1, 0, 60, "cmd.exe", "cmd.exe")
	dev := run(2, 1, 50, "node.exe", "node server.js")
	job := run(3, 1, 5, "python.exe", "python job.py")
	read := func(list ...process) Report { return analyze(append([]process{shell}, list...), nil, 99, now) }

	report := read(dev, job)
	if len(report.Scripts) != 2 || report.Scripts[0].ID == "" || report.Scripts[0].ID == report.Scripts[1].ID {
		t.Fatalf("%+v", report)
	}
	wait := WaitFor(report, []string{dev.key()})
	left := func(list ...process) string { return names(Report{Scripts: wait.Left(read(list...))}) }
	if got := left(dev, job); got != "Python:job.py" {
		t.Fatal(got)
	}
	// The next command of a chain counts, and so does a new run of the job.
	if got := left(dev, run(4, 1, 0, "ffmpeg.exe", "")); got != ":ffmpeg" {
		t.Fatal(got)
	}
	if got := left(dev, run(5, 1, 0, "python.exe", "python job.py")); got != "Python:job.py" {
		t.Fatal(got)
	}
	// A server that restarts is still left out, and its number can be used again.
	if got := left(run(6, 1, 0, "node.exe", "node server.js")); got != "" {
		t.Fatal(got)
	}
	if got := left(run(2, 1, 0, "python.exe", "python other.py")); got != "Python:other.py" {
		t.Fatal(got)
	}

	// Scripts beyond the end of the list are waited for too.
	var many []process
	for i := range most + 5 {
		many = append(many, run(uint32(10+i), 1, 1, "python.exe", fmt.Sprintf("python %d.py", i)))
	}
	full := read(many...)
	if got := len(WaitFor(full, nil).Left(full)); len(full.Scripts) != most || full.MoreScripts != 5 || got != most+5 {
		t.Fatal(len(full.Scripts), full.MoreScripts, got)
	}
	if w := Waiting(full.Scripts); w.Count != most || len(w.Scripts) != 3 || w.Unnamed().Count != most || w.Unnamed().Scripts != nil || (*Wait)(nil).Unnamed() != nil {
		t.Fatalf("%+v", w)
	}
}
