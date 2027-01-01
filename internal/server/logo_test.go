package server

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/png"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func drawn(t *testing.T, width, height int) []byte {
	t.Helper()
	var file bytes.Buffer
	require.NoError(t, png.Encode(&file, image.NewNRGBA(image.Rect(0, 0, width, height))))
	return file.Bytes()
}

func asked(picture []byte) string {
	return `{"picture":"` + base64.StdEncoding.EncodeToString(picture) + `"}`
}

func TestTheOwnersLogoIsKeptRedrawnAndTakenBack(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.signedInWithAModel()
	requireError(t, h.do(http.MethodGet, "/api/logo", "", cookie), http.StatusNotFound, "logo_not_found")

	kept := h.do(http.MethodPut, "/api/logo", asked(append(drawn(t, 256, 100), "<script>hidden</script>"...)), cookie)
	require.Equal(t, http.StatusOK, kept.Code, kept.Body.String())
	address := decode[settingsEnvelope](t, kept).Settings.Logo
	assert.Regexp(t, `^/api/logo\?v=[0-9a-f]{16}$`, address)

	shown := h.do(http.MethodGet, address, "", cookie)
	require.Equal(t, http.StatusOK, shown.Code)
	assert.Equal(t, "image/png", shown.Header().Get("Content-Type"))
	assert.Equal(t, drawn(t, 256, 100), shown.Body.Bytes())
	requireError(t, h.do(http.MethodGet, address, "", nil), http.StatusUnauthorized, "not_signed_in")

	back := h.do(http.MethodDelete, "/api/logo", "", cookie)
	require.Equal(t, http.StatusOK, back.Code, back.Body.String())
	assert.Empty(t, decode[settingsEnvelope](t, back).Settings.Logo)
	requireError(t, h.do(http.MethodGet, "/api/logo", "", cookie), http.StatusNotFound, "logo_not_found")
}

func TestALogoThatIsNotASmallPNGIsRefused(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.signedInWithAModel()

	whole := drawn(t, 20, 20)
	for name, picture := range map[string][]byte{
		"empty":    nil,
		"an SVG":   []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`),
		"cut off":  whole[:len(whole)-20],
		"too wide": drawn(t, 257, 1),
		"too tall": drawn(t, 1, 257),
	} {
		t.Run(name, func(t *testing.T) {
			requireError(t, h.do(http.MethodPut, "/api/logo", asked(picture), cookie), http.StatusBadRequest, "invalid_request")
		})
	}
	requireError(t, h.do(http.MethodPut, "/api/logo", asked(make([]byte, maxLogoBytes)), cookie), http.StatusBadRequest, "invalid_request")
}
