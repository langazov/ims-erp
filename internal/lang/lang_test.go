package lang

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestParse(t *testing.T) {
	for header, want := range map[string]Language{
		"":                        English,
		"bg":                      Bulgarian,
		"BG-bg,bg;q=0.9,en;q=0.8": Bulgarian,
		"en-US,en;q=0.9,bg;q=0.8": English,
		"de, bg;q=0.5":            Bulgarian,
		"en;q=0.2, bg;q=0.7":      Bulgarian,
		"bg;q=0":                  English,
		"bg;q=high":               English,
		"fr, *;q=0.1":             English,
	} {
		assert.Equal(t, want, Parse(header), header)
	}
}

func TestContext(t *testing.T) {
	assert.Equal(t, English, From(context.Background()))
	assert.Equal(t, Bulgarian, From(With(context.Background(), Bulgarian)))
}
