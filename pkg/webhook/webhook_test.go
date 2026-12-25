package webhook

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestVerify(t *testing.T) {
	at, body := time.Now(), []byte("message")
	header := Sign("secret", body, at)
	assert.True(t, Verify("secret", header, body, at))
	assert.True(t, Verify("secret", header+",v1=00", body, at), "one of several signatures fits")
	assert.False(t, Verify("other", header, body, at))
	assert.False(t, Verify("secret", header, []byte("changed"), at))
	assert.False(t, Verify("secret", header, body, at.Add(time.Hour)), "too old")
	assert.False(t, Verify("secret", header, body, at.Add(-time.Hour)), "from the future")
	assert.False(t, Verify("", Sign("", body, at), body, at), "no secret is set up")
	for _, bad := range []string{"", "v1=00", "t=x,v1=00", "t=" + header[2:12] + ",v1=zz"} {
		assert.False(t, Verify("secret", bad, body, at), bad)
	}
}
