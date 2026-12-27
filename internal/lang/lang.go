// Package lang carries the language of a request to the code that writes texts for people.
package lang

import (
	"context"
	"strconv"
	"strings"
)

// Language is a language the system can write in.
type Language string

const (
	English   Language = "en"
	Bulgarian Language = "bg"
)

type contextKey struct{}

// With returns a context that carries the language.
func With(ctx context.Context, language Language) context.Context {
	return context.WithValue(ctx, contextKey{}, language)
}

// From returns the language of the context, English if it has none.
func From(ctx context.Context) Language {
	if language, ok := ctx.Value(contextKey{}).(Language); ok {
		return language
	}
	return English
}

// Parse picks the preferred known language of an Accept-Language header, English if there is none.
func Parse(header string) Language {
	best, bestWeight := English, 0.0
	for _, entry := range strings.Split(header, ",") {
		tag, parameter, _ := strings.Cut(entry, ";")
		base, _, _ := strings.Cut(strings.ToLower(strings.TrimSpace(tag)), "-")
		weight := 1.0
		if q, ok := strings.CutPrefix(strings.TrimSpace(parameter), "q="); ok {
			parsed, err := strconv.ParseFloat(q, 64)
			if err != nil {
				continue
			}
			weight = parsed
		}
		if language := Language(base); (language == English || language == Bulgarian) && weight > bestWeight {
			best, bestWeight = language, weight
		}
	}
	return best
}
