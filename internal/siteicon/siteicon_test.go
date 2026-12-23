package siteicon

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"testing"
)

func square(side int, c color.Color) []byte {
	picture := image.NewNRGBA(image.Rect(0, 0, side, side))
	for y := range side {
		for x := range side {
			picture.Set(x, y, c)
		}
	}
	var out bytes.Buffer
	_ = png.Encode(&out, picture)
	return out.Bytes()
}

func ico(entries ...[]byte) []byte {
	file := []byte{0, 0, 1, 0, byte(len(entries)), 0}
	offset := 6 + 16*len(entries)
	var body []byte
	for _, entry := range entries {
		width, bits := byte(0), uint16(32)
		if !bytes.HasPrefix(entry, []byte("\x89PNG")) {
			width, bits = entry[4], binary.LittleEndian.Uint16(entry[14:])
		} else if config, _ := png.DecodeConfig(bytes.NewReader(entry)); config.Width < 256 {
			width = byte(config.Width)
		}
		file = append(file, width, width, 0, 0, 1, 0)
		file = binary.LittleEndian.AppendUint16(file, bits)
		file = binary.LittleEndian.AppendUint32(file, uint32(len(entry)))
		file = binary.LittleEndian.AppendUint32(file, uint32(offset+len(body)))
		body = append(body, entry...)
	}
	return append(file, body...)
}

// bitmap is a square icon with a transparent top row.
func bitmap(side, bits int) []byte {
	data := make([]byte, 40)
	binary.LittleEndian.PutUint32(data, 40)
	binary.LittleEndian.PutUint32(data[4:], uint32(side))
	binary.LittleEndian.PutUint32(data[8:], uint32(side*2))
	binary.LittleEndian.PutUint16(data[12:], 1)
	binary.LittleEndian.PutUint16(data[14:], uint16(bits))
	if bits <= 8 {
		for i := range 1 << bits {
			data = append(data, 10, 20, byte(200+i%2), 0)
		}
	}
	for range side {
		row := make([]byte, (side*bits+31)/32*4)
		for x := range side {
			switch bits {
			case 32:
				copy(row[x*4:], []byte{10, 20, 200, 0})
			case 24:
				copy(row[x*3:], []byte{10, 20, 200})
			}
		}
		data = append(data, row...)
	}
	for y := range side {
		row := make([]byte, (side+31)/32*4)
		if y == side-1 {
			for i := range row {
				row[i] = 255
			}
		}
		data = append(data, row...)
	}
	return data
}

func decode(t *testing.T, data []byte) image.Image {
	t.Helper()
	picture, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return picture
}

func TestSiteIconPrefersTheBestUsableLink(t *testing.T) {
	red, blue := color.NRGBA{220, 10, 10, 255}, color.NRGBA{10, 10, 220, 255}
	files := map[string][]byte{"/touch.png": square(180, red), "/small.png": square(16, blue), "/favicon.ico": ico(square(32, blue))}
	page := `<html><LINK rel='shortcut icon' href=/small.png sizes=16x16><link rel="mask-icon" href="/touch.png">
		<link rel="icon" type="image/svg+xml" href="/logo.svg"><link rel="icon" sizes="192x192" href="/missing.png?a=1&amp;b=2">
		<link href="/assets/../touch.png" rel="apple-touch-icon"></html>`
	var asked []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.String())
		switch data := files[r.URL.Path]; {
		case r.URL.Path == "/go":
			http.Redirect(w, r, "/login", http.StatusFound)
		case r.URL.Path == "/login":
			w.WriteHeader(http.StatusForbidden)
			fmt.Fprint(w, page)
		case data != nil:
			w.Write(data)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	icon, err := fetch(context.Background(), server.URL+"/go", server.Client())
	if err != nil {
		t.Fatal(err)
	}
	picture := decode(t, icon)
	if picture.Bounds().Dx() != Side || color.NRGBAModel.Convert(picture.At(40, 40)) != red {
		t.Fatal(picture.Bounds(), picture.At(40, 40))
	}
	if !slices.Equal(asked, []string{"/go", "/login", "/touch.png"}) {
		t.Fatal(asked)
	}
	// A page without links falls back to /favicon.ico, whatever its path was.
	page, asked = "<html>", nil
	if icon, err = fetch(context.Background(), server.URL+"/go", server.Client()); err != nil || decode(t, icon).Bounds().Dx() != 32 {
		t.Fatal(err, asked)
	}
	// Placeholders, HTML answers and other data are not icons.
	for name, data := range map[string][]byte{"blank": square(32, color.Transparent), "tiny": square(1, red), "html": []byte("<html>not found"), "svg": []byte("<svg/>"), "huge": bytes.Repeat([]byte{0}, maxIcon+1)} {
		files["/favicon.ico"] = data
		if _, err := fetch(context.Background(), server.URL, server.Client()); err == nil {
			t.Error(name, "was accepted")
		}
	}
	for _, address := range []string{"", "file:///C:/Windows/win.ini", "javascript:alert(1)", "https://"} {
		if _, err := Fetch(context.Background(), address); err == nil {
			t.Error(address, "was accepted")
		}
	}
}

func TestSiteIconLinksStayOnTheWeb(t *testing.T) {
	base, _ := url.Parse("https://example.com/a/b")
	got := iconLinks([]byte(`<link rel=icon href="data:image/png;base64,AA"><link rel=icon href="file:///c:/x.png"><link rel=icon href="//cdn.example/x.png"><link rel=icon>`), base)
	if !slices.Equal(got, []string{"https://cdn.example/x.png"}) {
		t.Fatal(got)
	}
}

func TestWindowsIconFormats(t *testing.T) {
	for _, bits := range []int{1, 4, 8, 24, 32} {
		icon, err := smallPNG(ico(bitmap(32, bits)))
		if err != nil {
			t.Fatal(bits, err)
		}
		picture := decode(t, icon)
		if _, _, _, alpha := picture.At(5, 0).RGBA(); alpha != 0 {
			t.Error(bits, "the masked row is visible")
		}
		if got := color.NRGBAModel.Convert(picture.At(5, 20)); got != (color.NRGBA{200, 20, 10, 255}) {
			t.Error(bits, got)
		}
	}
	icon, err := smallPNG(ico(bitmap(16, 32), square(128, color.White), square(48, color.White)))
	if err != nil || decode(t, icon).Bounds().Dx() != Side {
		t.Fatal("the large picture was not chosen", err)
	}
	// Damaged files must fail without a crash.
	whole := ico(bitmap(32, 8), square(64, color.White))
	for cut := range len(whole) {
		_, _ = smallPNG(whole[:cut])
		broken := bytes.Clone(whole)
		broken[cut] ^= 0xff
		_, _ = smallPNG(broken)
	}
}
