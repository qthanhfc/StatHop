package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"syncvoice/internal/overview"
	"syncvoice/internal/receiver"
)

func TestStudioServerFormUsesStoredOptions(t *testing.T) {
	f := studioServerForm{Host: "vmass-test", User: "monitor", SSHPort: "2022", PrometheusHost: "localhost", PrometheusPort: "9091", Mount: "/data", Nginx: "reverse-proxy", Postgres: "database", Redis: "redis-1", TLSHost: "test.invalid"}
	c, err := f.connection()
	if err != nil || c.SSHHost != "monitor@vmass-test" || c.SSHPort != 2022 || c.PrometheusPort != 9091 || c.Checks.RedisContainer != "redis-1" || c.Mount != "/data" {
		t.Fatalf("bad connection %+v %v", c, err)
	}
	file := filepath.Join(t.TempDir(), "test-vps.json")
	saved := overviewVPSSettings{Enabled: true, Connection: c}
	if err := writeOverviewVPSSettings(file, saved); err != nil {
		t.Fatal(err)
	}
	if readOverviewVPSSettings(file) != saved {
		t.Fatal("lost options on reload")
	}
	for _, invalid := range []studioServerForm{
		{}, {Host: "monitor@vmass-test", User: "monitor"}, {Host: "vmass-test", SSHPort: "65536"}, {Host: "vmass-test", TLSHost: "not a host"}, {Host: "vmass-test", Redis: "?"}, {Local: true, LocalPort: "80"},
	} {
		if _, err := invalid.connection(); err == nil {
			t.Errorf("accepted invalid form %+v", invalid)
		}
	}
	f.Local = true
	f.LocalPort = "19090"
	c, err = f.connection()
	if err != nil || c.LocalPort != 19090 || c.SSHHost != "" || !c.Valid() {
		t.Fatal("local mode reused SSH fields")
	}
	if readOverviewVPSSettings(file) != saved {
		t.Fatal("validation modified saved settings")
	}
}

func TestStudioKeepsConnectionOnPC(t *testing.T) {
	d := desktop{}
	d.studio.owner = &d
	d.dashboard.overview.vps.settings = overviewVPSSettings{Enabled: true, Connection: overview.VPSConnection{SSHHost: "private-alias", SSHPort: 2122}}
	for _, page := range []string{"devices", "sources", "remote", "inbox", "alerts", "layout", "settings"} {
		d.studio.page = page
		var state studioState
		d.studio.desktopState(&state)
		payload, err := json.Marshal(state)
		if err != nil || strings.Contains(string(payload), "private-alias") != (page == "sources") {
			t.Fatalf("unexpected VPS fields in %s", page)
		}
	}
	d.publishPhoneDashboard(time.Now(), overview.PhoneAI{})
	payload, err := json.Marshal(d.phoneDashboard())
	if err != nil || strings.Contains(string(payload), "private-alias") || strings.Contains(string(payload), "sshPort") {
		t.Fatal("private connection in phone data")
	}
}
func TestStudioRecipientsStayExplicit(t *testing.T) {
	online := []receiver.Device{{ID: 1}, {ID: 2}}
	for _, ids := range [][]uint64{{}, {1, 1}, {3}, {1, 3}, {1, 2, 3}} {
		if studioRecipients(online, ids) {
			t.Errorf("accepted %+v", ids)
		}
	}
	if !studioRecipients(online, []uint64{2, 1}) || !studioRecipients(online, []uint64{1}) || studioRecipients(online[:1], []uint64{2}) {
		t.Fatal("destination changed")
	}
}
func TestStudioFileActionsUseStableKeys(t *testing.T) {
	d := desktop{}
	d.studio.owner = &d
	now := time.Now()
	dir := filepath.Join(t.TempDir(), "private-folder")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "file.pdf")
	d.transfer.incoming.model.files = []receivedFile{{Path: path, When: now}}
	d.transfer.history.rows = []outboundRow{{name: "file.pdf", path: path, when: now.Add(time.Minute)}}
	rows := d.studioFiles()
	if len(rows) != 2 || !rows[0].Sent || rows[1].Sent || rows[0].Key == rows[1].Key {
		t.Fatal("incorrect mixed history")
	}
	jsonRows, _ := json.Marshal(rows)
	if strings.Contains(string(jsonRows), "private-folder") {
		t.Fatal("sent absolute path")
	}
	d.transfer.incoming.model.files = append([]receivedFile{{Path: path + "-other", When: now.Add(2 * time.Minute)}}, d.transfer.incoming.model.files...)
	if d.studioFiles()[2].Key != rows[1].Key {
		t.Fatal("selection shifted")
	}
	d.studio.fileAction(studioAction{Action: "resend", Key: rows[1].Key})
	if d.transfer.sending || d.studio.feedback == "" {
		t.Fatal("sent with no eligible phone")
	}
	d.studio.fileAction(studioAction{Action: "copy-file", Key: rows[1].Key})
	if !strings.Contains(d.studio.feedback, "Không tìm thấy") {
		t.Fatal("missing file not detected")
	}
	var request studioAction
	if json.Unmarshal([]byte(`{"Action":"drop","paths":["C:/unknown"]}`), &request) != nil || request.paths != nil {
		t.Fatal("accepted arbitrary paths from page")
	}
}

func TestStudioFormReportsInvalidPortInSelectedLanguage(t *testing.T) {
	form := studioServerForm{Local: true, LocalPort: "80"}
	for english, message := range map[bool]string{
		false: "Nhập cổng chuyển tiếp từ 1024 đến 65535.",
		true:  "Enter a forwarded port from 1024 to 65535.",
	} {
		if _, err := form.parseConnection(english); err == nil || err.Error() != message {
			t.Fatalf("english=%t: %v", english, err)
		}
	}
}
