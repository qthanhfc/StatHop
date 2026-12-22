package main

import (
	"fmt"
	"strings"
	"sync/atomic"
	"time"

	"github.com/lxn/walk"
	"github.com/lxn/walk/declarative"

	"syncvoice/internal/overview"
)

type overviewHostView struct {
	current                                  overview.HostSnapshot
	settings                                 overviewHostSettings
	sampleSeconds                            atomic.Int32
	sampleRequested                          atomic.Bool
	title, cpu, ram, storage, network, power *walk.TextLabel
	cpuBar, ramBar                           *walk.ProgressBar
}

func (d *desktop) overviewHostWidgets() declarative.Widget {
	h := &d.dashboard.overview.host
	bar := func(target **walk.ProgressBar) declarative.Widget {
		return declarative.ProgressBar{AssignTo: target, MaxValue: 100, MinSize: declarative.Size{Height: 7}, MaxSize: declarative.Size{Height: 7}}
	}
	return declarative.Composite{
		Background: declarative.SolidColorBrush{Color: desktopWhite},
		Layout:     declarative.VBox{Margins: desktopMargins(12), Spacing: 7},
		Children: []declarative.Widget{
			desktopText(&h.title, 13, desktopInk, true),
			desktopText(&h.cpu, 10, desktopInk, true), bar(&h.cpuBar),
			desktopText(&h.ram, 10, desktopInk, true), bar(&h.ramBar),
			desktopText(&h.storage, 10, desktopInk, false),
			desktopText(&h.network, 10, desktopInk, false),
			desktopText(&h.power, 10, desktopMuted, false),
		},
	}
}
func showOverviewText(w *walk.TextLabel, txt string) {
	if w.Text() != txt {
		_ = w.SetText(txt)
	}
}
func showOverviewBar(w *walk.ProgressBar, show bool, percent float64) {
	if w.Visible() != show {
		w.SetVisible(show)
	}
	if show {
		v := int(percent + 0.5)
		if w.Value() != v {
			w.SetValue(v)
		}
	}
}
func overviewSize(b uint64) string {
	const gb = 1 << 30
	if b >= 1024*gb {
		return fmt.Sprintf("%.1f TiB", float64(b)/(1024*gb))
	}
	if b >= gb {
		return fmt.Sprintf("%.1f GiB", float64(b)/gb)
	}
	return fmt.Sprintf("%.0f MiB", float64(b)/(1<<20))
}
func overviewRate(b float64) string {
	if b >= 1<<20 {
		return fmt.Sprintf("%.1f MiB/s", b/(1<<20))
	}
	return fmt.Sprintf("%.1f KiB/s", b/(1<<10))
}
func (d *desktop) renderOverviewHost(now time.Time) {
	h := &d.dashboard.overview.host
	if h.title == nil {
		return
	}
	showOverviewText(h.title, d.text("Hệ thống Windows", "Windows system"))
	x := h.current
	maxAge := time.Duration(max(8, h.settings.SampleSeconds+5)) * time.Second
	fresh := !x.At.IsZero() && now.Sub(x.At) < maxAge
	none := d.text("Chưa có số liệu", "No reading yet")
	cpu := none
	if fresh && x.CPUOK {
		cpu = fmt.Sprintf(d.text("%.0f%% tải · %d luồng logic", "%.0f%% load · %d logical processors"), x.CPU, x.CPUs)
	}
	showOverviewText(h.cpu, "CPU  ·  "+cpu)
	showOverviewBar(h.cpuBar, fresh && x.CPUOK, x.CPU)
	ram := none
	var used float64
	if fresh && x.MemoryTotal > 0 {
		used = 100 * float64(x.MemoryUsed) / float64(x.MemoryTotal)
		ram = fmt.Sprintf(d.text("%s / %s đang dùng (%.0f%%)", "%s / %s in use (%.0f%%)"), overviewSize(x.MemoryUsed), overviewSize(x.MemoryTotal), used)
	}
	showOverviewText(h.ram, "RAM  ·  "+ram)
	showOverviewBar(h.ramBar, fresh && x.MemoryTotal > 0, used)
	var drives []string
	if fresh {
		for _, disk := range x.Storage {
			drives = append(drives, fmt.Sprintf(d.text("%s còn %s / %s", "%s %s free / %s"), disk.Name, overviewSize(disk.Available), overviewSize(disk.Total)))
		}
	}
	if len(drives) == 0 {
		drives = append(drives, none)
	}
	showOverviewText(h.storage, d.text("Ổ đĩa  ·  ", "Storage  ·  ")+strings.Join(drives, "\n"))
	network := none
	if fresh && x.Network.Known {
		if x.Network.Active == 0 {
			network = d.text("Không có card vật lý đang kết nối", "No active physical adapter")
		} else {
			network = fmt.Sprintf(d.text("%d card vật lý đang kết nối", "%d active physical adapter(s)"), x.Network.Active)
			if x.Network.WiFi > 0 || x.Network.Ethernet > 0 {
				network += fmt.Sprintf(" (Wi-Fi %d, Ethernet %d)", x.Network.WiFi, x.Network.Ethernet)
			}
			if x.Network.RateOK {
				network += d.text("\nNhận ", "\nReceive ") + overviewRate(x.Network.Down) + d.text(" · Gửi ", " · Send ") + overviewRate(x.Network.Up)
			}
		}
	}
	showOverviewText(h.network, d.text("Mạng  ·  ", "Network  ·  ")+network)
	power := none
	if fresh {
		mins := int64(x.Uptime / time.Minute)
		power = fmt.Sprintf(d.text("%d ngày %d giờ %02d phút", "%d d %d h %02d min"), mins/1440, (mins/60)%24, mins%60)
		if b := x.Battery; b != nil {
			power += fmt.Sprintf(d.text("  ·  Pin %d%%", "  ·  Battery %d%%"), b.Percent)
			if b.ACOK && b.OnAC {
				power += d.text(" (cắm điện)", " (plugged in)")
			}
		}
	}
	showOverviewText(h.power, d.text("Từ lần khởi động  ·  ", "System uptime  ·  ")+power)
}
