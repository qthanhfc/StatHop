package main

import (
	"context"
	"encoding/binary"
	"strings"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"

	"syncvoice/internal/receiver"
)

var clipboardLineBreaks = strings.NewReplacer("\r\n", "\r\n", "\r", "\r\n", "\n", "\r\n")

func scanTextClipboardData(text string) []byte {
	units, err := windows.UTF16FromString(clipboardLineBreaks.Replace(text))
	if err != nil {
		return nil
	}
	data := make([]byte, len(units)*2)
	for i, unit := range units {
		binary.LittleEndian.PutUint16(data[2*i:], unit)
	}
	return data
}

func (p *windowsFilePaste) captureScanText(ctx context.Context) receiver.PasteScanText {
	target, ok := p.captureTarget(ctx, false)
	if !ok {
		return nil
	}
	return func(ctx context.Context, text string) receiver.FileResult {
		data := scanTextClipboardData(text)
		if len(data) == 0 {
			return receiver.ImagePasteBlocked
		}
		return p.commit(ctx, target, []clipboardFormat{{id: win.CF_UNICODETEXT, data: data}})
	}
}

// Paste formatted text as data, never as Enter or Tab key presses.
func (p *windowsFilePaste) copyText(text string) receiver.FileResult {
	data := scanTextClipboardData(text)
	if len(data) == 0 {
		return receiver.ImagePasteBlocked
	}
	target := filePasteTarget{sequence: clipboardSequence(), manual: true}
	return p.commit(context.Background(), target, []clipboardFormat{{id: win.CF_UNICODETEXT, data: data}})
}

func (p *windowsFilePaste) pasteFormatted(text string) receiver.Delivery {
	ctx := context.Background()
	paste := p.captureScanText(ctx)
	if paste == nil {
		return receiver.NoFocus
	}
	switch paste(ctx, text) {
	case receiver.ImagePasteRequested:
		return receiver.Sent
	case receiver.ImageFocusChanged:
		return receiver.NoFocus
	case receiver.ImagePasteUncertain:
		return receiver.Uncertain
	default:
		return receiver.Blocked
	}
}
