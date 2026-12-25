// Package webhook signs messages between servers and checks their signatures.
package webhook

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strconv"
	"strings"
	"time"
)

const maxAge = 5 * time.Minute

// Sign returns the header "t=<unix time>,v1=<signature>", where the signature is the
// HMAC-SHA256 of the time, a dot and the payload.
func Sign(secret string, payload []byte, at time.Time) string {
	timestamp := strconv.FormatInt(at.Unix(), 10)
	return "t=" + timestamp + ",v1=" + hex.EncodeToString(signature(secret, timestamp, payload))
}

// Verify reports whether a header made by Sign fits the payload and is recent.
func Verify(secret, header string, payload []byte, at time.Time) bool {
	if secret == "" {
		return false
	}
	var timestamp string
	var signatures []string
	for part := range strings.SplitSeq(header, ",") {
		key, value, _ := strings.Cut(strings.TrimSpace(part), "=")
		switch key {
		case "t":
			timestamp = value
		case "v1":
			signatures = append(signatures, value)
		}
	}
	seconds, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil {
		return false
	}
	if age := at.Sub(time.Unix(seconds, 0)); age > maxAge || age < -maxAge {
		return false
	}
	expected := signature(secret, timestamp, payload)
	return slices.ContainsFunc(signatures, func(one string) bool {
		given, err := hex.DecodeString(one)
		return err == nil && hmac.Equal(given, expected)
	})
}

func signature(secret, timestamp string, payload []byte) []byte {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestamp + "."))
	mac.Write(payload)
	return mac.Sum(nil)
}
