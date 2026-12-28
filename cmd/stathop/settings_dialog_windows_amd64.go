package main

import (
	"time"
	"unsafe"

	"github.com/lxn/walk"
	"github.com/lxn/walk/declarative"
	"github.com/lxn/win"
)

var (
	settingsLine       = walk.RGB(225, 229, 233)
	settingsSuccess    = walk.RGB(230, 244, 236)
	settingsWarning    = walk.RGB(251, 241, 225)
	settingsWarningInk = walk.RGB(92, 54, 4)
	settingsError      = walk.RGB(252, 235, 233)
	settingsErrorInk   = walk.RGB(180, 35, 24)
)

type settingsDialog struct {
	window          **walk.Dialog
	title, subtitle string
	width, height   int
	initialFocus    func()
	save, cancel    **walk.PushButton
	body, footer    []declarative.Widget
}

func (s settingsDialog) create(owner walk.Form) error {
	header := []declarative.Widget{settingsText(s.title, 17, desktopInk, true)}
	if s.subtitle != "" {
		header = append(header, settingsText(s.subtitle, 10, desktopMuted, false))
	}
	if err := (declarative.Dialog{
		AssignTo: s.window, Title: "StatHop — " + s.title, Visible: false,
		MinSize:       declarative.Size{Width: 420, Height: 300},
		Font:          declarative.Font{Family: "Segoe UI", PointSize: 10},
		DefaultButton: s.save, CancelButton: s.cancel,
		Background: declarative.SolidColorBrush{Color: desktopCanvas},
		Layout:     declarative.VBox{MarginsZero: true, SpacingZero: true},
		Children: []declarative.Widget{
			declarative.Composite{
				Background: declarative.SolidColorBrush{Color: desktopWhite},
				Layout:     declarative.VBox{Margins: desktopMargins(16), Spacing: 4},
				Children:   header,
			},
			declarative.ScrollView{
				Layout:   declarative.VBox{Margins: desktopMargins(16), Spacing: 10, Alignment: declarative.AlignHNearVNear},
				Children: s.body,
			},
			declarative.Composite{
				Background: declarative.SolidColorBrush{Color: desktopWhite},
				Layout:     declarative.HBox{Margins: desktopMargins(12), Spacing: 8, Alignment: declarative.AlignHNearVCenter},
				Children:   s.footer,
			},
		},
	}).Create(owner); err != nil {
		return err
	}
	dialog := *s.window
	if err := dialog.SetSize(walk.Size{Width: s.width, Height: s.height}); err != nil {
		dialog.Dispose()
		return err
	}
	if s.save != nil {
		styleSettingsButton(*s.save)
	}
	dialog.Starting().Attach(func() {
		size := walk.SizeFrom96DPI(walk.Size{Width: s.width, Height: s.height}, dialog.DPI())
		bounds := owner.BoundsPixels()
		var monitor win.MONITORINFO
		monitor.CbSize = uint32(unsafe.Sizeof(monitor))
		if win.GetMonitorInfo(win.MonitorFromWindow(owner.Handle(), win.MONITOR_DEFAULTTONEAREST), &monitor) {
			left, top, right, bottom := int(monitor.RcWork.Left), int(monitor.RcWork.Top), int(monitor.RcWork.Right), int(monitor.RcWork.Bottom)
			size.Width = min(size.Width, right-left)
			size.Height = min(size.Height, bottom-top)
			bounds.X = max(left, min(bounds.X+(bounds.Width-size.Width)/2, right-size.Width))
			bounds.Y = max(top, min(bounds.Y+(bounds.Height-size.Height)/2, bottom-size.Height))
		} else {
			bounds.X += (bounds.Width - size.Width) / 2
			bounds.Y += (bounds.Height - size.Height) / 2
		}
		bounds.Width, bounds.Height = size.Width, size.Height
		_ = dialog.SetBoundsPixels(bounds)
		if s.initialFocus != nil {
			s.initialFocus()
		}
	})
	return nil
}

func settingsText(text string, size int, color walk.Color, bold bool) declarative.TextLabel {
	label := desktopText(nil, size, color, bold)
	label.Text = text
	return label
}

func settingsInlineText(label **walk.Label, text string, size int, color walk.Color, bold bool) declarative.Label {
	return declarative.Label{
		AssignTo: label, Text: text, TextColor: color, NoPrefix: true,
		Font: declarative.Font{Family: "Segoe UI", PointSize: size, Bold: bold},
	}
}

func settingsCard(title string, children ...declarative.Widget) declarative.Composite {
	if title != "" {
		children = append([]declarative.Widget{settingsText(title, 11, desktopInk, true)}, children...)
	}
	return declarative.Composite{
		Background: declarative.SolidColorBrush{Color: settingsLine},
		Layout:     declarative.VBox{Margins: desktopMargins(1), SpacingZero: true},
		Children: []declarative.Widget{declarative.Composite{
			Background: declarative.SolidColorBrush{Color: desktopWhite},
			Layout:     declarative.VBox{Margins: desktopMargins(12), Spacing: 8, Alignment: declarative.AlignHNearVNear},
			Children:   children,
		}},
	}
}

func settingsNotice(text string) declarative.Widget {
	return settingsStatusPanel(nil, settingsWarning, settingsText(text, 10, settingsWarningInk, false))
}

func settingsStatusPanel(panel **walk.Composite, color walk.Color, children ...declarative.Widget) declarative.Composite {
	return declarative.Composite{
		AssignTo:   panel,
		Background: declarative.SolidColorBrush{Color: color},
		Layout:     declarative.VBox{Margins: desktopMargins(12), Spacing: 4},
		Children:   children,
	}
}

func setSettingsPanelColor(panel *walk.Composite, color walk.Color) {
	if brush, ok := panel.Background().(*walk.SolidColorBrush); ok && brush.Color() == color {
		return
	}
	if brush, err := walk.NewSolidColorBrush(color); err == nil {
		panel.SetBackground(brush)
		panel.ForEachDescendant(func(widget walk.Widget) bool {
			widget.Invalidate()
			return true
		})
	}
}

func settingsRow(children ...declarative.Widget) declarative.Composite {
	return declarative.Composite{
		Layout:   declarative.HBox{MarginsZero: true, Spacing: 8, Alignment: declarative.AlignHNearVCenter},
		Children: children,
	}
}

func settingsButton(button **walk.PushButton, text string, click func()) declarative.PushButton {
	return declarative.PushButton{
		AssignTo: button, Text: text, OnClicked: click, MinSize: declarative.Size{Height: 34},
		Font: declarative.Font{Family: "Segoe UI", PointSize: 10, Bold: true},
	}
}

func setSettingsMessage(label *walk.TextLabel, message string, color walk.Color) {
	if label.TextColor() != color {
		label.SetTextColor(color)
	}
	label.SetText(message)
	setSettingsVisible(label, message != "")
}

func setSettingsVisible(widget walk.Widget, visible bool) {
	style := win.GetWindowLong(widget.Handle(), win.GWL_STYLE)
	if (style&win.WS_VISIBLE != 0) != visible {
		widget.SetVisible(visible)
	}
}

func (d *desktop) watchSettingsDialog(dialog *walk.Dialog, refresh func()) func() {
	done := make(chan struct{})
	go func() {
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				d.onUI(func() {
					if !dialog.IsDisposed() {
						refresh()
					}
				})
			case <-done:
				return
			}
		}
	}()
	return func() { close(done) }
}
