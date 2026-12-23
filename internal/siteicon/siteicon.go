// Package siteicon reads the icon of a website as a small PNG.
package siteicon

import (
	"bytes"
	"context"
	"errors"
	"html"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	// Side is the largest width and height of the returned icon.
	Side      = 96
	maxPage   = 512 << 10
	maxIcon   = 1 << 20
	maxPixels = 2048
	maxTries  = 4
)

var (
	errNoIcon = errors.New("the site has no usable icon")
	linkTag   = regexp.MustCompile(`(?is)<link\b[^>]*>`)
	attribute = regexp.MustCompile(`(?is)([a-z-]+)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'>]+))`)
)

func newClient() *http.Client {
	return &http.Client{Timeout: 6 * time.Second, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) >= 5 || !web(r.URL) {
			return http.ErrUseLastResponse
		}
		return nil
	}}
}

func web(u *url.URL) bool {
	return (u.Scheme == "https" || u.Scheme == "http") && u.Host != ""
}

// Fetch asks only the site itself and the address that its page names for the
// icon. The result is always encoded again, so nothing from the site is passed on.
func Fetch(ctx context.Context, site string) ([]byte, error) {
	return fetch(ctx, site, newClient())
}

func fetch(ctx context.Context, site string, client *http.Client) ([]byte, error) {
	address, err := url.Parse(site)
	if err != nil || !web(address) {
		return nil, errNoIcon
	}
	var candidates []string
	if page, final, err := get(ctx, client, address.String(), maxPage, true); err == nil {
		address = final
		candidates = iconLinks(page, final)
	}
	candidates = append(candidates[:min(len(candidates), maxTries-1)], address.ResolveReference(&url.URL{Path: "/favicon.ico"}).String())
	for _, candidate := range candidates {
		data, _, err := get(ctx, client, candidate, maxIcon, false)
		if err != nil {
			continue
		}
		if icon, err := smallPNG(data); err == nil {
			return icon, nil
		}
	}
	return nil, errNoIcon
}

func get(ctx context.Context, client *http.Client, address string, limit int64, partial bool) ([]byte, *url.URL, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, nil, err
	}
	// Some sites answer unknown programs with an error page.
	request.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) StatHop")
	response, err := client.Do(request)
	if err != nil {
		return nil, nil, err
	}
	defer response.Body.Close()
	// A page that needs a sign-in can still name its icon.
	if !partial && response.StatusCode != http.StatusOK {
		return nil, nil, errNoIcon
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, limit+1))
	if int64(len(data)) > limit {
		if !partial {
			return nil, nil, errNoIcon
		}
		data = data[:limit]
	} else if err != nil {
		return nil, nil, err
	}
	return data, response.Request.URL, nil
}

// iconLinks returns the icons named by the page, best first.
func iconLinks(page []byte, base *url.URL) []string {
	type link struct {
		address string
		score   int
	}
	var links []link
	for _, tag := range linkTag.FindAll(page, 64) {
		values := map[string]string{}
		for _, match := range attribute.FindAllSubmatch(tag, -1) {
			values[strings.ToLower(string(match[1]))] = html.UnescapeString(string(match[2]) + string(match[3]) + string(match[4]))
		}
		touch := false
		icon := false
		for _, rel := range strings.Fields(strings.ToLower(values["rel"])) {
			touch = touch || strings.HasPrefix(rel, "apple-touch-icon")
			icon = icon || rel == "icon"
		}
		reference, err := url.Parse(strings.TrimSpace(values["href"]))
		if !touch && !icon || err != nil || values["href"] == "" {
			continue
		}
		address := base.ResolveReference(reference)
		if !web(address) || strings.Contains(values["type"], "svg") || strings.HasSuffix(strings.ToLower(address.Path), ".svg") {
			continue
		}
		size := 32
		if touch {
			size = 180
		}
		for _, one := range strings.Fields(strings.ToLower(values["sizes"])) {
			width, _, _ := strings.Cut(one, "x")
			if number, err := strconv.Atoi(width); err == nil && number > 0 {
				size = number
			}
		}
		// Large enough icons first, and among them the smallest download.
		score := size
		if size >= Side {
			score = 10000 - min(size, 5000)
		}
		links = append(links, link{address.String(), score})
	}
	slices.SortStableFunc(links, func(a, b link) int { return b.score - a.score })
	var addresses []string
	for _, one := range links {
		if !slices.Contains(addresses, one.address) {
			addresses = append(addresses, one.address)
		}
	}
	return addresses
}

func smallPNG(data []byte) ([]byte, error) {
	var picture image.Image
	var err error
	if entry := icoPicture(data); entry != nil {
		picture = entry
	} else {
		config, _, configErr := image.DecodeConfig(bytes.NewReader(data))
		if configErr != nil || config.Width < 1 || config.Height < 1 || config.Width > maxPixels || config.Height > maxPixels {
			return nil, errNoIcon
		}
		if picture, _, err = image.Decode(bytes.NewReader(data)); err != nil {
			return nil, err
		}
	}
	if blank(picture) {
		return nil, errNoIcon
	}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, shrink(picture)); err != nil {
		return nil, err
	}
	return encoded.Bytes(), nil
}

// blank finds the invisible placeholder that some sites use as their icon.
func blank(picture image.Image) bool {
	bounds := picture.Bounds()
	if bounds.Dx() < 8 || bounds.Dy() < 8 {
		return true
	}
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			if _, _, _, alpha := picture.At(x, y).RGBA(); alpha > 0x1000 {
				return false
			}
		}
	}
	return true
}

// shrink averages the source pixels under each target pixel and keeps the shape.
func shrink(source image.Image) image.Image {
	bounds := source.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	longest := max(width, height)
	if longest <= Side {
		return source
	}
	toWidth, toHeight := max(1, width*Side/longest), max(1, height*Side/longest)
	target := image.NewRGBA(image.Rect(0, 0, toWidth, toHeight))
	for y := range toHeight {
		top, bottom := y*height/toHeight, max((y+1)*height/toHeight, y*height/toHeight+1)
		for x := range toWidth {
			left, right := x*width/toWidth, max((x+1)*width/toWidth, x*width/toWidth+1)
			var sum [4]uint64
			for sy := top; sy < bottom; sy++ {
				for sx := left; sx < right; sx++ {
					r, g, b, a := source.At(bounds.Min.X+sx, bounds.Min.Y+sy).RGBA() // Premultiplied, like image.RGBA.
					sum[0], sum[1], sum[2], sum[3] = sum[0]+uint64(r), sum[1]+uint64(g), sum[2]+uint64(b), sum[3]+uint64(a)
				}
			}
			count := uint64((bottom-top)*(right-left)) * 257
			offset := target.PixOffset(x, y)
			for i := range sum {
				target.Pix[offset+i] = byte(sum[i] / count)
			}
		}
	}
	return target
}
