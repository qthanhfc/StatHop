package translation

import (
	"context"
	"errors"
	"strings"
)

var ErrTooManySegments = errors.New("too many text segments to translate")

func Preview(ctx context.Context, source, target Language, text string) (string, error) {
	return preview(ctx, localService+"/translate", source, target, text)
}

func preview(ctx context.Context, endpoint string, source, target Language, text string) (string, error) {
	// Send lines and tab-separated cells in one request and keep their separators local.
	type span struct{ start, end int }
	var spans []span
	var segments []string
	cursor := 0
	for part := range strings.FieldsFuncSeq(text, func(r rune) bool { return r == '\n' || r == '\t' }) {
		segment := strings.TrimSpace(part)
		if segment == "" {
			continue
		}
		start := cursor + strings.Index(text[cursor:], segment)
		cursor = start + len(segment)
		spans = append(spans, span{start, cursor})
		segments = append(segments, segment)
		if len(segments) > 80 {
			return "", ErrTooManySegments
		}
	}
	if len(segments) == 0 {
		return "", errors.New("empty translation")
	}
	translated, err := requestTranslation[[]string](ctx, endpoint, source, target, segments)
	if err != nil {
		return "", err
	}
	if len(translated) != len(spans) {
		return "", errors.New("LibreTranslate returned an incomplete translation")
	}
	var result strings.Builder
	cursor = 0
	for index, segment := range translated {
		segment = strings.TrimSpace(segment)
		if segment == "" {
			return "", errors.New("LibreTranslate returned an empty translation segment")
		}
		segment = strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ", "\t", " ").Replace(segment)
		result.WriteString(text[cursor:spans[index].start])
		result.WriteString(segment)
		cursor = spans[index].end
	}
	result.WriteString(text[cursor:])
	return result.String(), nil
}
