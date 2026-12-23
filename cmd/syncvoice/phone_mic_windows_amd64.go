package main

import (
	"context"
	"encoding/base64"
	"errors"
	"net"

	"github.com/lxn/walk"
	"github.com/skip2/go-qrcode"

	"syncvoice/internal/phonemic"
)

type studioPhoneMic struct {
	Status string
	QR     string `json:",omitempty"`
	Copied bool   `json:",omitempty"`
}

// The desktop UI owns the visible state and the active cancellation function.
type desktopPhoneMic struct {
	view   studioPhoneMic
	cancel context.CancelFunc
	link   string
	id     uint64
}

func (m *desktopPhoneMic) stop() {
	m.id++
	if m.cancel != nil {
		m.cancel()
		m.cancel = nil
	}
	m.link = ""
	m.view = studioPhoneMic{}
}

func (d *desktop) startPhoneMic() {
	m := &d.phoneMic
	if m.cancel != nil {
		return
	}
	ip := d.listenIP
	if !ip.Is4() || !ip.IsPrivate() {
		m.view = studioPhoneMic{Status: "network"}
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.id++
	id := m.id
	m.cancel = cancel
	m.view = studioPhoneMic{Status: "starting"}
	setStatus := func(status, link, qr string, done bool) {
		d.onUI(func() {
			if m.id != id {
				return
			}
			if done {
				m.cancel()
				m.cancel = nil
			}
			d.logger().Info("microphone", "status", status)
			m.view = studioPhoneMic{Status: status, QR: qr}
			m.link = link
			d.studio.refresh()
		})
	}
	go func() {
		output, err := phonemic.OpenCable()
		if err != nil {
			status := "audio"
			if errors.Is(err, phonemic.ErrCableMissing) {
				status = "cable"
			}
			setStatus(status, "", "", true)
			return
		}
		defer output.Close()
		if ctx.Err() != nil {
			return
		}
		listener, err := phonemic.Listen(ip)
		if err != nil {
			setStatus("network", "", "", true)
			return
		}
		defer listener.Close()
		link := listener.Link()
		png, err := qrcode.Encode(link, qrcode.Medium, 230)
		if err != nil {
			setStatus("error", "", "", true)
			return
		}
		setStatus("waiting", link, base64.StdEncoding.EncodeToString(png), false)
		linked := false
		err = listener.Serve(ctx, output.WriteFrame, func(state phonemic.State) {
			linked = true
			if state == phonemic.Reconnecting {
				setStatus("reconnecting", "", "", false)
			} else {
				setStatus("live", "", "", false)
			}
		})
		if ctx.Err() != nil {
			return
		}
		status := "ended"
		var timeout net.Error
		if !linked && errors.As(err, &timeout) && timeout.Timeout() {
			status = "expired"
		} else if err != nil {
			status = "error"
		}
		setStatus(status, "", "", true)
	}()
}

func (d *desktop) copyPhoneMicLink() {
	m := &d.phoneMic
	if m.view.Status == "waiting" && m.link != "" {
		m.view.Copied = walk.Clipboard().SetText(m.link) == nil
	}
}
