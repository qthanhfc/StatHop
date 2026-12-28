package localui

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/skip2/go-qrcode"

	"stathop/internal/imagestore"
	"stathop/internal/locale"
	"stathop/internal/localnet"
	"stathop/internal/receiver"
	"stathop/internal/receiver/web"
	"stathop/internal/translation"
	"stathop/internal/updates"
)

type Keyboard struct {
	Type         func(string) receiver.Delivery
	CaptureFocus func(context.Context) receiver.FocusGuard
	Status       func() KeyboardStatus
	Enable       func()
}

type KeyboardStatus struct {
	Message locale.Text `json:"message"`
	Ready   bool        `json:"ready"`
}

type controller struct {
	address  string
	name     string
	token    string
	keyboard Keyboard
	discover func() ([]localnet.Candidate, error)
	stop     context.CancelFunc
	output   translation.Settings
	images   *imagestore.Settings
	update   updates.Status

	mu         sync.Mutex
	networks   []localnet.Candidate
	selected   netip.Addr
	phone      *receiver.Server
	generation uint64
	qr         string
	expires    time.Time
}

//go:embed web
var assets embed.FS

func Run(ctx context.Context, name string, keyboard Keyboard, openBrowser func(string) error) error {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer listener.Close()

	ctx, stop := context.WithCancel(ctx)
	defer stop()
	desk := &controller{
		address: listener.Addr().String(), name: name, token: rand.Text(),
		keyboard: keyboard, discover: localnet.Candidates, stop: stop,
		images: imagestore.OpenSettings(imagestore.DefaultFolder()),
		update: updates.Initial(),
	}
	go desk.output.Watch(ctx, nil)
	go desk.checkForUpdates(ctx)
	defer desk.close()
	// A missing network at startup can be fixed from the control page.
	_ = desk.newPairing("")

	server := &http.Server{
		Handler: desk.routes(), ReadHeaderTimeout: 3 * time.Second,
		ReadTimeout: 6 * time.Second, WriteTimeout: 10 * time.Second,
		IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8 << 10,
	}
	done := make(chan error, 1)
	go func() { done <- server.Serve(listener) }()

	address := "http://" + desk.address + "/#" + desk.token
	fmt.Println("StatHop · Control panel / Bảng điều khiển")
	fmt.Println(address)
	if err := openBrowser(address); err != nil {
		fmt.Println("Open the address above in your browser. / Mở địa chỉ trên trong trình duyệt.")
	}

	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdown); err != nil {
			server.Close()
			return err
		}
		return nil
	}
}

func (c *controller) checkForUpdates(ctx context.Context) {
	status := updates.Check(ctx, false)
	if ctx.Err() != nil {
		return
	}
	c.mu.Lock()
	c.update = status
	c.mu.Unlock()
}

func (c *controller) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", asset("index.html", "text/html; charset=utf-8"))
	mux.HandleFunc("GET /stathop-icon-64.png", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Write(uiassets.AppIconPNG())
	})
	mux.HandleFunc("GET /desktop.js", asset("desktop.js", "text/javascript; charset=utf-8"))
	styles := uiassets.DesktopStyles()
	mux.HandleFunc("GET /studio.css", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		io.WriteString(w, styles)
	})
	mux.HandleFunc("GET /desktop.css", asset("desktop.css", "text/css; charset=utf-8"))
	mux.HandleFunc("GET /language.js", locale.ServeScript)
	mux.HandleFunc("GET /api/state", c.authorize(c.state))
	mux.HandleFunc("POST /api/pair", c.authorize(c.pair))
	mux.HandleFunc("POST /api/disconnect", c.authorize(c.disconnect))
	mux.HandleFunc("POST /api/rename", c.authorize(c.rename))
	mux.HandleFunc("POST /api/access", c.authorize(c.changeAccess))
	mux.HandleFunc("POST /api/output-language", c.authorize(c.outputLanguage))
	mux.HandleFunc("POST /api/image-folder", c.authorize(c.imageFolder))
	mux.HandleFunc("POST /api/enable", c.authorize(c.enable))
	mux.HandleFunc("POST /api/quit", c.authorize(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
		c.stop()
	}))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data:; font-src data:; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
		if r.Host != c.address {
			http.Error(w, "Unexpected host", http.StatusMisdirectedRequest)
			return
		}
		if origin := r.Header.Get("Origin"); origin != "" && origin != "http://"+c.address {
			http.Error(w, "Unexpected origin", http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func (c *controller) authorize(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if subtle.ConstantTimeCompare([]byte(c.token), []byte(token)) != 1 {
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

type networkOption struct {
	IP    string `json:"ip"`
	Label string `json:"label"`
}

type desktopState struct {
	Online             map[uint64]bool              `json:"online,omitempty"`
	Access             map[uint64]receiver.Access   `json:"access,omitempty"`
	Networks           []networkOption              `json:"networks"`
	Selected           string                       `json:"selected"`
	Devices            []receiver.Device            `json:"devices"`
	Generation         uint64                       `json:"generation"`
	QR                 string                       `json:"qr"`
	QRSeconds          int                          `json:"qrSeconds,omitempty"`
	QRExpired          bool                         `json:"qrExpired,omitempty"`
	TypedAddress       string                       `json:"typedAddress,omitempty"`
	TypedCode          string                       `json:"typedCode,omitempty"`
	Keyboard           KeyboardStatus               `json:"keyboard"`
	CanEnable          bool                         `json:"canEnable"`
	OutputLanguage     translation.Language         `json:"outputLanguage"`
	OutputOptions      []translation.LanguageOption `json:"outputOptions"`
	TranslationOnline  bool                         `json:"translationOnline"`
	TranslationAddress string                       `json:"translationAddress"`
	ImageFolder        string                       `json:"imageFolder,omitempty"`
	Update             updates.Status               `json:"update"`
}

func (c *controller) state(w http.ResponseWriter, _ *http.Request) {
	output := c.output.Status()
	result := desktopState{
		Keyboard: c.keyboard.Status(), CanEnable: c.keyboard.Enable != nil,
		OutputLanguage: output.Selected, OutputOptions: output.Options, TranslationOnline: output.Online,
		TranslationAddress: translation.LocalAddress,
	}
	c.mu.Lock()
	result.Update = c.update
	if c.images != nil {
		result.ImageFolder = c.images.Folder().Path
	}
	for _, nic := range c.networks {
		ip := nic.IP.String()
		result.Networks = append(result.Networks, networkOption{IP: ip, Label: nic.Name + " · " + ip})
	}
	if c.phone != nil {
		result.Devices = c.phone.Devices()
		result.Access = make(map[uint64]receiver.Access, len(result.Devices))
		result.Online = make(map[uint64]bool, len(result.Devices))
		for _, d := range result.Devices {
			v, ok := c.phone.DeviceConnection(d.ID)
			if ok {
				result.Access[d.ID] = v.Access
				result.Online[d.ID] = v.Online
			}
		}
		result.Generation = c.generation
		result.Selected = c.selected.String()
	}
	if c.qr != "" {
		remaining := time.Until(c.expires)
		if remaining > 0 {
			result.QR = c.qr
			result.QRSeconds = int((remaining + time.Second - 1) / time.Second)
			if c.phone != nil {
				result.TypedAddress, result.TypedCode = c.phone.TypedPairing()
			}
		} else {
			result.QRExpired = true
		}
	}
	c.mu.Unlock()
	reply(w, http.StatusOK, result)
}

func (c *controller) pair(w http.ResponseWriter, r *http.Request) {
	var input struct {
		IP string `json:"ip"`
	}
	if !decode(w, r, &input) {
		return
	}
	if err := c.newPairing(input.IP); err != nil {
		reply(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (c *controller) newPairing(requested string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.phone != nil && c.phone.HasDevices() {
		if requested != "" && requested != c.selected.String() {
			return errors.New("networkInUse")
		}
		return c.issueQR()
	}

	networks, err := c.discover()
	if err != nil || len(networks) == 0 {
		c.networks = nil
		return errors.New("networkRequired")
	}
	c.networks = networks
	network := networks[0]
	if requested == "" && c.selected.IsValid() {
		for _, candidate := range networks {
			if candidate.IP == c.selected {
				network = candidate
				break
			}
		}
	} else if requested != "" {
		index := slices.IndexFunc(networks, func(candidate localnet.Candidate) bool {
			return candidate.IP.String() == requested
		})
		if index < 0 {
			return errors.New("networkChanged")
		}
		network = networks[index]
	}
	selected := network.IP

	if c.phone != nil && c.selected != selected {
		c.phone.CancelPairing()
		if c.phone.HasDevices() {
			return errors.New("networkInUse")
		}
		c.phone.Close()
		c.phone, c.qr, c.expires = nil, "", time.Time{}
	}
	if c.phone == nil {
		var images receiver.ImageOptions
		if c.images != nil {
			images.Folder = c.images.Folder
		}
		site, err := receiver.ReadSiteTLS()
		if err != nil {
			return errors.New("siteTLSInvalid")
		}
		var siteTLS *receiver.SiteTLS
		if site.Enabled() {
			siteTLS = &site
		}
		phone, err := receiver.Listen(selected, c.name, c.keyboard.Type, c.paired, receiver.SendOptions{
			SiteTLS: siteTLS, Tailnet: network.Tailnet,
			SelectedOutput: c.output.Selected, CaptureFocus: c.keyboard.CaptureFocus, Images: images,
			Documents: receiver.DocumentOptions{Folder: images.Folder},
		})
		if err != nil {
			return errors.New("networkUnavailable")
		}
		c.phone, c.selected = phone, selected
		c.generation++
	}
	return c.issueQR()
}

// This control panel exposes only typing and sending files to the receiving folder.
const localPhoneAccess = receiver.UseInput | receiver.SendFiles

func (c *controller) issueQR() error {
	address, expires := c.phone.NewPairingFor(localPhoneAccess, receiver.SessionLifetime)
	image, err := qrcode.Encode(address, qrcode.Medium, 240)
	if address == "" || err != nil {
		c.phone.CancelPairing()
		c.qr, c.expires = "", time.Time{}
		return errors.New("qrFailed")
	}
	c.qr = "data:image/png;base64," + base64.StdEncoding.EncodeToString(image)
	c.expires = expires
	return nil
}

func (c *controller) paired(phone *receiver.Server, expires time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.phone == phone && c.expires.Equal(expires) {
		c.qr, c.expires = "", time.Time{}
	}
}

func (c *controller) disconnect(w http.ResponseWriter, r *http.Request) {
	var input struct {
		ID, Generation uint64
	}
	if !decode(w, r, &input) {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.phone == nil || c.generation != input.Generation {
		reply(w, http.StatusConflict, map[string]string{"error": "deviceMissing"})
		return
	}
	c.phone.Disconnect(input.ID)
	w.WriteHeader(http.StatusNoContent)
}

func (c *controller) changeAccess(w http.ResponseWriter, r *http.Request) {
	var input struct {
		ID, Generation uint64
		Access         receiver.Access
	}
	if !decode(w, r, &input) {
		return
	}
	if input.Access&^localPhoneAccess != 0 {
		reply(w, 400, map[string]string{"error": "invalidAccess"})
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.phone == nil || c.generation != input.Generation || c.phone.SetDeviceAccess(input.ID, input.Access) != nil {
		reply(w, 404, map[string]string{"error": "deviceMissing"})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (c *controller) rename(w http.ResponseWriter, r *http.Request) {
	var input struct {
		ID         uint64 `json:"id"`
		Generation uint64 `json:"generation"`
		Name       string `json:"name"`
	}
	if !decode(w, r, &input) {
		return
	}
	c.mu.Lock()
	err := receiver.ErrDeviceNotFound
	if c.phone != nil && input.Generation == c.generation {
		err = c.phone.RenameDevice(input.ID, input.Name)
	}
	c.mu.Unlock()
	switch err {
	case nil:
		w.WriteHeader(http.StatusNoContent)
	case receiver.ErrInvalidDeviceName:
		reply(w, http.StatusBadRequest, map[string]string{"error": "invalidName"})
	default:
		reply(w, http.StatusNotFound, map[string]string{"error": "deviceMissing"})
	}
}

func (c *controller) enable(w http.ResponseWriter, r *http.Request) {
	if c.keyboard.Enable == nil {
		http.NotFound(w, r)
		return
	}
	c.keyboard.Enable()
	w.WriteHeader(http.StatusNoContent)
}

func (c *controller) outputLanguage(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Language translation.Language `json:"language"`
	}
	if !decode(w, r, &input) {
		return
	}
	if !c.output.Select(input.Language) {
		reply(w, http.StatusBadRequest, map[string]string{"error": "invalidOutputLanguage"})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (c *controller) imageFolder(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Path string `json:"path"`
	}
	if !decode(w, r, &input) {
		return
	}
	if c.images == nil || c.images.Select(input.Path) != nil {
		reply(w, http.StatusBadRequest, map[string]string{"error": "invalidImageFolder"})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (c *controller) close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.phone != nil {
		c.phone.Close()
		c.phone = nil
	}
}

func decode(w http.ResponseWriter, r *http.Request, target any) bool {
	mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if mediaType != "application/json" {
		http.Error(w, "Unsupported media type", http.StatusUnsupportedMediaType)
		return false
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
	decoder.DisallowUnknownFields()
	if decoder.Decode(target) != nil || decoder.Decode(new(any)) != io.EOF {
		http.Error(w, "Invalid request", http.StatusBadRequest)
		return false
	}
	return true
}

func reply(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(value)
}

func asset(name, contentType string) http.HandlerFunc {
	data, err := assets.ReadFile("web/" + name)
	if err != nil {
		panic(err)
	}
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", contentType)
		w.Write(data)
	}
}
