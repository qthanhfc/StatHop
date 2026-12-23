package main

import (
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/lxn/win"

	"syncvoice/internal/receiver"
)

// screenSettings are saved with the other remote control settings. An exported
// settings file leaves them out: importing one must not open the screen.
type screenSettings struct {
	Enabled     bool   `json:"enabled,omitempty"`
	ViewOnly    bool   `json:"viewOnly,omitempty"`
	AlwaysAsk   bool   `json:"alwaysAsk,omitempty"`
	IdleMinutes int    `json:"idleMinutes"`
	Detail      string `json:"detail,omitempty"`
}

var screenIdleChoices = []int{0, 5, 15, 60}

// The picture width for each choice. Zero adapts it to the connection.
var screenDetails = map[string]int{"": 0, "sharp": 2560, "light": 1280}

func (s screenSettings) valid() bool {
	_, detail := screenDetails[s.Detail]
	return detail && slices.Contains(screenIdleChoices, s.IdleMinutes)
}

func (s screenSettings) receiver() receiver.ScreenSettings {
	return receiver.ScreenSettings{Enabled: s.Enabled, ViewOnly: s.ViewOnly, AlwaysAsk: s.AlwaysAsk,
		Idle: time.Duration(s.IdleMinutes) * time.Minute, Detail: screenDetails[s.Detail]}
}

type desktopScreen struct {
	settings atomic.Pointer[receiver.ScreenSettings]
	input    windowsScreenInput

	mu         sync.Mutex
	question   *popup
	questionID string
	bar        *popup
}

func (v *desktopScreen) configure(settings screenSettings) {
	next := settings.receiver()
	v.settings.Store(&next)
}

func (d *desktop) screenOptions() receiver.ScreenOptions {
	v := &d.screen
	return receiver.ScreenOptions{
		Settings: func() receiver.ScreenSettings {
			if settings := v.settings.Load(); settings != nil {
				return *settings
			}
			return receiver.ScreenSettings{}
		},
		Open:    openWindowsScreen,
		Input:   v.input.apply,
		Release: v.input.release,
		Ask: func(server *receiver.Server, request receiver.ScreenRequest) {
			d.onUI(func() { d.askScreen(server, request) })
		},
		Asked:   v.dismiss,
		Changed: func(view *receiver.ScreenView) { d.onUI(func() { d.showScreenBar(view) }) },
	}
}

const (
	screenAllowID = 101
	screenWatchID = 102
	screenStopID  = 103
)

func (d *desktop) askScreen(server *receiver.Server, request receiver.ScreenRequest) {
	if !time.Now().Before(request.Expires) {
		return
	}
	question := screenQuestion(d.english, request)
	answer := func(id int32) {
		inputHeld.Store(false)
		trust := false
		for _, button := range question.buttons {
			trust = trust || button.check && button.isOn
		}
		choice := receiver.ScreenAnswer{Allow: id == screenAllowID || id == screenWatchID, Control: id == screenAllowID && request.CanControl, Trust: trust}
		if err := server.AnswerScreen(request.ID, choice); err != nil {
			d.logger().Warn("screen answer not applied", "error", err)
		}
	}
	question.pressed = answer
	v := &d.screen
	v.mu.Lock()
	if v.question != nil {
		v.question.close()
	}
	v.question, v.questionID = question, request.ID
	inputHeld.Store(true)
	question.open()
	v.mu.Unlock()
	if !server.ScreenAsking(request.ID) {
		// The phone gave up before this question reached the screen.
		v.dismiss(request.ID)
	}
}

// dismiss removes the question after an answer, a timeout or a cancelled request.
func (v *desktopScreen) dismiss(id string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.question != nil && v.questionID == id {
		v.question.close()
		v.question, v.questionID = nil, ""
		inputHeld.Store(false)
	}
}

func (d *desktop) showScreenBar(view *receiver.ScreenView) {
	v := &d.screen
	v.mu.Lock()
	if v.bar != nil {
		v.bar.close()
		v.bar = nil
	}
	if view != nil {
		v.bar = screenBar(d.english, *view, func() {
			d.onUI(func() {
				if d.server != nil {
					d.server.StopScreen()
				}
			})
		})
		v.bar.open()
	}
	v.mu.Unlock()
	d.refreshRemoteBorder()
	d.studio.refresh()
}

func popupLabel(text string) func() string { return func() string { return text } }

func screenQuestion(english bool, request receiver.ScreenRequest) *popup {
	text := func(vi, en string) string {
		if english {
			return en
		}
		return vi
	}
	name := request.Device.Name(english)
	const width, margin = 460, 24
	inner := int32(width - 2*margin)
	explain := text("Điện thoại sẽ thấy mọi thứ đang mở, kể cả tin nhắn, và có thể bấm chuột, gõ phím.",
		"The phone will see everything that is open, including messages, and can click and type.")
	if !request.CanControl {
		explain = text("Điện thoại sẽ thấy mọi thứ đang mở, kể cả tin nhắn. Điện thoại không bấm chuột hay gõ phím được.",
			"The phone will see everything that is open, including messages. It cannot click or type.")
	}
	p := &popup{title: "StatHop", width: width, texts: []popupText{
		{popupLabel("StatHop"), [4]int32{margin, 18, 200, 20}, 13, 400, popupSoft, win.DT_LEFT | win.DT_SINGLELINE},
		{func() string { return popupClock(time.Until(request.Expires)) }, [4]int32{width - margin - 80, 18, 80, 20}, 13, 400, popupSoft, win.DT_RIGHT | win.DT_SINGLELINE},
		{popupLabel(text("Cho "+name+" xem màn hình này?", "Let "+name+" view this screen?")), [4]int32{margin, 44, inner, 30}, 20, 600, popupInk, win.DT_LEFT | win.DT_SINGLELINE | win.DT_END_ELLIPSIS},
		{popupLabel(explain), [4]int32{margin, 80, inner, 46}, 14, 400, popupSoft, win.DT_LEFT | win.DT_WORDBREAK},
	}}
	top := int32(138)
	button := func(id int32, label string, fill, ink win.COLORREF) *popupButton {
		return &popupButton{id: id, text: label, fill: fill, ink: ink}
	}
	// Refusing comes first and has the focus, so a stray Enter allows nothing.
	choices := []*popupButton{button(win.IDCANCEL, text("Từ chối", "Refuse"), popupControl, popupInk)}
	if request.CanControl {
		choices = append(choices, button(screenWatchID, text("Chỉ xem", "View only"), popupControl, popupInk),
			button(screenAllowID, text("Cho phép", "Allow"), popupAccent, popupOnAccent))
	} else {
		choices = append(choices, button(screenWatchID, text("Cho xem", "Allow viewing"), popupAccent, popupOnAccent))
	}
	if request.CanTrust {
		check := &popupButton{id: popupCheckID, check: true, bounds: [4]int32{margin, top, inner, 34},
			text: text("Lần sau không hỏi với "+name, "Don't ask again for "+name)}
		top += 44
		p.buttons = append(p.buttons, check)
	}
	const gap = 10
	size := (inner - gap*int32(len(choices)-1)) / int32(len(choices))
	for index, choice := range choices {
		choice.bounds = [4]int32{margin + int32(index)*(size+gap), top, size, 44}
	}
	// The buttons come first, because the first one gets the focus.
	p.buttons = append(choices, p.buttons...)
	p.height = top + 44 + margin
	return p
}

func screenBar(english bool, view receiver.ScreenView, stop func()) *popup {
	name := view.Device.Name(english)
	label, button := name+" đang xem màn hình", "Dừng"
	if view.Control {
		label = name + " đang xem và điều khiển"
	}
	if english {
		label, button = name+" is viewing the screen", "Stop"
		if view.Control {
			label = name + " is viewing and controlling"
		}
	}
	width := int32(420)
	return &popup{title: "StatHop", width: width, height: 46, bar: true, dot: true,
		texts: []popupText{
			{popupLabel(label), [4]int32{36, 0, width - 36 - 150, 46}, 14, 600, popupInk, win.DT_LEFT | win.DT_VCENTER | win.DT_SINGLELINE | win.DT_END_ELLIPSIS},
			{func() string { return popupClock(time.Since(view.Since)) }, [4]int32{width - 148, 0, 60, 46}, 13, 400, popupSoft, win.DT_RIGHT | win.DT_VCENTER | win.DT_SINGLELINE},
		},
		buttons: []*popupButton{{id: screenStopID, text: button, fill: popupStop, ink: popupOnAccent, bounds: [4]int32{width - 78, 5, 72, 36}}},
		pressed: func(int32) { stop() },
	}
}

func (d *desktop) screenState() studioScreen {
	state := studioScreen{screenSettings: d.remote.Screen}
	if d.remembered != nil {
		for _, phone := range d.remembered.Phones() {
			if phone.Screen != "" {
				state.Trusted = append(state.Trusted, phone.Name(d.english))
			}
		}
	}
	if d.server != nil {
		if view, watching := d.server.ScreenViewing(); watching {
			state.Viewer = view.Device.Name(d.english)
		}
	}
	return state
}
