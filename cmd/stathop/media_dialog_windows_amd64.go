package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/lxn/walk"
	"github.com/lxn/walk/declarative"
)

type mediaAppRow struct {
	app       windowsMediaApp
	checked   bool
	inCatalog bool
}

type mediaAppChooser struct {
	walk.TableModelBase
	rows    []mediaAppRow
	visible []*mediaAppRow
	english bool
	changed func()
}

func newMediaAppChooser(catalog, saved []windowsMediaApp, english bool) *mediaAppChooser {
	checked := make(map[string]bool)
	savedApps := make(map[string]windowsMediaApp)
	for _, app := range saved {
		if app.Kind != "" && app.Kind != "app" {
			continue
		}
		checked[app.id()] = true
		savedApps[app.id()] = app
	}
	model := &mediaAppChooser{english: english}
	for _, app := range catalog {
		id := app.id()
		if original, ok := savedApps[id]; ok {
			app = original
		}
		model.rows = append(model.rows, mediaAppRow{app: app, checked: checked[id], inCatalog: true})
		delete(checked, id)
	}
	for _, app := range saved {
		if app.Kind != "" && app.Kind != "app" {
			continue
		}
		id := app.id()
		if checked[id] {
			model.rows = append(model.rows, mediaAppRow{app: app, checked: true})
			delete(checked, id)
		}
	}
	model.filter("")
	return model
}

func (m *mediaAppChooser) RowCount() int { return len(m.visible) }
func (m *mediaAppChooser) Value(row, column int) any {
	app := m.visible[row]
	if column == 0 {
		return app.app.Name
	}
	if !app.inCatalog {
		if m.english {
			return "Not listed"
		}
		return "Vắng trong danh sách"
	}
	if app.app.PackageID != "" {
		if m.english {
			return "Packaged"
		}
		return "Đóng gói"
	}
	return "Desktop"
}
func (m *mediaAppChooser) Checked(row int) bool { return m.visible[row].checked }
func (m *mediaAppChooser) SetChecked(row int, checked bool) error {
	if m.visible[row].checked != checked {
		m.visible[row].checked = checked
		if m.changed != nil {
			m.changed()
		}
	}
	return nil
}

func (m *mediaAppChooser) filter(query string) {
	query = strings.ToLower(strings.TrimSpace(query))
	m.visible = m.visible[:0]
	for i := range m.rows {
		if strings.Contains(strings.ToLower(m.rows[i].app.Name), query) {
			m.visible = append(m.visible, &m.rows[i])
		}
	}
	m.PublishRowsReset()
}

func (m *mediaAppChooser) selected() []windowsMediaApp {
	var selected []windowsMediaApp
	for _, row := range m.rows {
		if row.checked {
			selected = append(selected, row.app)
		}
	}
	return selected
}

func (m *mediaAppChooser) selectedCount() int {
	count := 0
	for _, row := range m.rows {
		if row.checked {
			count++
		}
	}
	return count
}

func (d *desktop) chooseMediaApps() {
	catalog, err := windowsMediaCatalog()
	if err != nil {
		walk.MsgBox(d.window, "StatHop", d.text("Chưa đọc được danh sách ứng dụng Windows.", "Could not read the Windows app list."), walk.MsgBoxOK|walk.MsgBoxIconError)
		return
	}
	d.showMediaAppsDialog(d.window, catalog)
}

func (d *desktop) showMediaAppsDialog(owner walk.Form, catalog []windowsMediaApp) {
	d.mediaApps.mu.RLock()
	selected := slices.Clone(d.mediaApps.selected)
	d.mediaApps.mu.RUnlock()
	model := newMediaAppChooser(catalog, selected, d.english)
	var dialog *walk.Dialog
	var save, cancel *walk.PushButton
	var search *walk.LineEdit
	var table *walk.TableView
	var count *walk.Label
	var empty, feedback *walk.TextLabel
	searchLabel := d.text("Tìm theo tên", "Find by name")
	updateResults := func() {
		emptyText := ""
		if model.RowCount() == 0 {
			if strings.TrimSpace(search.Text()) != "" {
				emptyText = d.text("Không tìm thấy ứng dụng phù hợp.", "No apps match your search.")
			} else {
				emptyText = d.text("Chưa có ứng dụng nào trong danh sách Windows.", "The Windows app list is empty.")
			}
		}
		setSettingsMessage(empty, emptyText, desktopMuted)
		setSettingsVisible(table, model.RowCount() > 0)
	}
	settings := settingsDialog{
		window: &dialog, title: d.text("Ứng dụng Media", "Media apps"),
		subtitle: d.text("Các ứng dụng đã chọn xuất hiện trong tab Media trên điện thoại. Chạm tên ứng dụng để mở trên PC.",
			"Selected apps appear in the phone’s Media tab. Tap an app to open it on this PC."),
		width: 570, height: 540, save: &save, cancel: &cancel,
		body: []declarative.Widget{
			settingsCard(searchLabel,
				declarative.LineEdit{
					AssignTo: &search, Name: "mediaSearch",
					Accessibility: declarative.Accessibility{Name: searchLabel},
					OnTextChanged: func() {
						if table != nil {
							model.filter(search.Text())
							updateResults()
						}
					},
				},
				desktopText(&empty, 10, desktopMuted, false),
				declarative.TableView{
					AssignTo: &table, Name: "mediaApplications", Model: model, CheckBoxes: true,
					AlternatingRowBG: true, LastColumnStretched: true, NotSortableByHeaderClick: true,
					MinSize: declarative.Size{Height: 232}, CustomRowHeight: 24,
					Columns: []declarative.TableViewColumn{
						{Title: d.text("Ứng dụng", "App"), Width: 245},
						{Title: d.text("Loại", "Type"), Width: 145},
					},
				},
				desktopText(&feedback, 9, settingsErrorInk, false),
			),
		},
		footer: []declarative.Widget{
			settingsInlineText(&count, "", 9, desktopMuted, true),
			declarative.HSpacer{},
			settingsButton(&cancel, d.text("Hủy", "Cancel"), func() { dialog.Cancel() }),
			settingsButton(&save, d.text("Lưu", "Save"), func() {
				chosen := model.selected()
				chosenByID := make(map[string]windowsMediaApp)
				for _, app := range chosen {
					chosenByID[app.id()] = app
				}
				var merged []windowsMediaApp
				for _, app := range selected {
					if app.Kind != "" && app.Kind != "app" {
						merged = append(merged, app)
						continue
					}
					if item, ok := chosenByID[app.id()]; ok {
						merged = append(merged, item)
						delete(chosenByID, app.id())
					}
				}
				for _, app := range chosen {
					if _, ok := chosenByID[app.id()]; ok {
						merged = append(merged, app)
						delete(chosenByID, app.id())
					}
				}
				if err := d.mediaApps.save(merged); err != nil {
					setSettingsMessage(feedback, d.text("Chưa lưu được danh sách ứng dụng.", "Could not save the selected apps."), settingsErrorInk)
					return
				}
				d.renderSettingsDetails()
				dialog.Accept()
			}),
		},
	}
	if err := settings.create(owner); err != nil {
		walk.MsgBox(owner, "StatHop", err.Error(), walk.MsgBoxOK|walk.MsgBoxIconError)
		return
	}
	defer dialog.Dispose()
	model.changed = func() {
		n := model.selectedCount()
		label := fmt.Sprintf(d.text("Đã chọn %d ứng dụng", "%d apps selected"), n)
		if d.english && n == 1 {
			label = "1 app selected"
		}
		count.SetText(label)
	}
	model.changed()
	updateResults()
	feedback.SetVisible(false)
	dialog.Run()
}
