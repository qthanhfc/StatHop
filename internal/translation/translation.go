package translation

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

type Language string

const (
	Original   Language = "original"
	Vietnamese Language = "vi"
	English    Language = "en"
)

const LocalAddress = "127.0.0.1:5700"

const localService = "http://" + LocalAddress

// Use a direct loopback connection even when the desktop has a proxy configured.
var localClient = &http.Client{
	Transport: &http.Transport{
		DialContext:     (&net.Dialer{Timeout: 2 * time.Second}).DialContext,
		IdleConnTimeout: 30 * time.Second,
	},
	Timeout: 16 * time.Second,
	CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

func Translate(ctx context.Context, language Language, text string) (string, error) {
	return translate(ctx, localService+"/translate", language, text)
}

func translate(ctx context.Context, address string, language Language, text string) (string, error) {
	bodyText := strings.TrimSpace(text)
	if bodyText == "" {
		return "", errors.New("invalid translation request")
	}
	result, err := requestTranslation[string](ctx, address, "auto", language, bodyText)
	if err != nil {
		return "", err
	}
	translated := strings.TrimSpace(result)
	if translated == "" {
		return "", errors.New("LibreTranslate returned empty text")
	}
	start := strings.Index(text, bodyText)
	return text[:start] + translated + text[start+len(bodyText):], nil
}

func requestTranslation[T string | []string](ctx context.Context, address string, source, target Language, text T) (T, error) {
	var result struct {
		Text T `json:"translatedText"`
	}
	if (source != "auto" && !providerCode(source)) || !providerCode(target) || source == target {
		return result.Text, errors.New("invalid translation languages")
	}
	payload, err := json.Marshal(struct {
		Text   T        `json:"q"`
		Source Language `json:"source"`
		Target Language `json:"target"`
		Format string   `json:"format"`
	}{text, source, target, "text"})
	if err != nil {
		return result.Text, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, address, bytes.NewReader(payload))
	if err != nil {
		return result.Text, err
	}
	req.Header.Set("Content-Type", "application/json")

	res, err := localClient.Do(req)
	if err != nil {
		return result.Text, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return result.Text, fmt.Errorf("LibreTranslate returned HTTP %d", res.StatusCode)
	}
	decoder := json.NewDecoder(io.LimitReader(res.Body, 64<<10))
	if err := decoder.Decode(&result); err != nil {
		return result.Text, err
	}
	return result.Text, nil
}
