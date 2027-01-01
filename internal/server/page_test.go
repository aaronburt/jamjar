package server

import (
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var testPage = fstest.MapFS{
	"index.html":                 {Data: []byte(`<!doctype html><html><head><meta name="csp-nonce" content="JAMJAR_STYLE_NONCE"><link rel="stylesheet" href="/assets/app-1a2b.css"></head><body><div id="root"></div><script type="module" src="/assets/app-9f8e.js"></script></body></html>`)},
	"assets/app-9f8e.js":         {Data: []byte(`console.log("jamjar")`)},
	"assets/app-1a2b.css":        {Data: []byte(`body{margin:0}`)},
	"assets/gabarito-77aa.woff2": {Data: []byte("wOF2 not really a typeface")},
	"assets/lid-55cc.svg":        {Data: []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`)},
}

var nonceInPage = regexp.MustCompile(`<meta name="csp-nonce" content="([A-Za-z0-9_-]{22,})">`)

func TestThePageAnswersAtEveryAddressThatIsNotTheCoresOwn(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")

	for _, address := range []string{"/", "/jobs/12", "/settings", "/sign-in", "/anything/else?x=1", "/favicon.ico", "/assets-of-mine"} {
		answer := h.do(http.MethodGet, address, "", nil)

		require.Equal(t, http.StatusOK, answer.Code, address)
		assert.Equal(t, "text/html; charset=utf-8", answer.Header().Get("Content-Type"), address)
		assert.Equal(t, "no-store", answer.Header().Get("Cache-Control"), address)
		assert.Contains(t, answer.Body.String(), `<div id="root"></div>`, address)
		assert.NotContains(t, answer.Body.String(), "JAMJAR_STYLE_NONCE", address)
	}
}

func TestThePageCarriesAFreshPassCodeThatItsContentRuleAllows(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")

	first := h.do(http.MethodGet, "/", "", nil)
	second := h.do(http.MethodGet, "/", "", nil)

	firstCode := nonceInPage.FindStringSubmatch(first.Body.String())
	secondCode := nonceInPage.FindStringSubmatch(second.Body.String())
	require.Len(t, firstCode, 2, first.Body.String())
	require.Len(t, secondCode, 2, second.Body.String())
	assert.NotEqual(t, firstCode[1], secondCode[1])
	assert.Equal(t,
		"default-src 'self'; style-src 'self' 'nonce-"+firstCode[1]+"'; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'",
		first.Header().Get("Content-Security-Policy"))
	assert.Contains(t, second.Header().Get("Content-Security-Policy"), "'nonce-"+secondCode[1]+"'")
}

func TestBuiltFilesAreServedUnderAssetsAndMayBeKeptForAYear(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	types := map[string]string{
		"/assets/app-9f8e.js":         "text/javascript; charset=utf-8",
		"/assets/app-1a2b.css":        "text/css; charset=utf-8",
		"/assets/gabarito-77aa.woff2": "font/woff2",
		"/assets/lid-55cc.svg":        "image/svg+xml",
	}

	for address, contentType := range types {
		answer := h.do(http.MethodGet, address, "", nil)

		require.Equal(t, http.StatusOK, answer.Code, address)
		assert.Equal(t, contentType, answer.Header().Get("Content-Type"), address)
		assert.Equal(t, "public, max-age=31536000, immutable", answer.Header().Get("Cache-Control"), address)
		assert.Equal(t, string(testPage[strings.TrimPrefix(address, "/")].Data), answer.Body.String(), address)
	}
}

func TestAMissingFileUnderAssetsIsNotFoundRatherThanThePage(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")

	for _, address := range []string{"/assets/app-0000.js", "/assets", "/assets/", "/assets/nested/app-9f8e.js", "/assets/index.html"} {
		answer := h.do(http.MethodGet, address, "", nil)

		assert.Equal(t, http.StatusNotFound, answer.Code, address)
		assert.NotContains(t, answer.Body.String(), `<div id="root">`, address)
		assert.Empty(t, answer.Header().Get("Cache-Control"), address)
	}
	for _, address := range []string{"/assets/../index.html", "/assets/%2e%2e/index.html", "/assets/..%2findex.html"} {
		answer := h.do(http.MethodGet, address, "", nil)

		assert.NotEqual(t, http.StatusOK, answer.Code, address)
		assert.NotContains(t, answer.Body.String(), `<div id="root">`, address)
	}
}

func TestPageAddressesAnswerOnlyToReading(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")

	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodPatch} {
		for _, address := range []string{"/", "/jobs/12", "/assets/app-9f8e.js"} {
			answer := h.do(method, address, "", nil, "Sec-Fetch-Site", "same-origin")

			assert.Equal(t, http.StatusMethodNotAllowed, answer.Code, method+" "+address)
		}
	}
	head := h.do(http.MethodHead, "/", "", nil)
	assert.Equal(t, http.StatusOK, head.Code)
}

func TestTheCoresOwnAddressesStillAnswerAsBefore(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")

	health := h.do(http.MethodGet, "/healthz", "", nil)
	unknown := h.do(http.MethodGet, "/api/nothing-here", "", nil)
	session := h.do(http.MethodGet, "/api/session", "", nil)

	assert.Equal(t, http.StatusOK, health.Code)
	assert.NotContains(t, health.Body.String(), "root")
	assert.Equal(t, http.StatusUnauthorized, unknown.Code)
	assert.Equal(t, "application/json", unknown.Header().Get("Content-Type"))
	assert.Equal(t, "application/json", session.Header().Get("Content-Type"))
}

func TestEveryAnswerCarriesTheSecurityHeaders(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")

	for _, address := range []string{"/", "/jobs/12", "/assets/app-9f8e.js", "/assets/app-0000.js", "/healthz", "/api/session", "/api/jobs", "/api/nothing-here", "/api/live"} {
		answer := h.do(http.MethodGet, address, "", nil)
		headers := answer.Header()

		assert.Regexp(t, `^default-src 'self'; style-src 'self' 'nonce-[A-Za-z0-9_-]{22,}'; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'$`, headers.Get("Content-Security-Policy"), address)
		assert.Equal(t, "nosniff", headers.Get("X-Content-Type-Options"), address)
		assert.Equal(t, "no-referrer", headers.Get("Referrer-Policy"), address)
		assert.Equal(t, "same-origin", headers.Get("Cross-Origin-Opener-Policy"), address)
		assert.Equal(t, "same-origin", headers.Get("Cross-Origin-Resource-Policy"), address)
		assert.Empty(t, headers.Get("Strict-Transport-Security"), address)
		assert.Empty(t, headers.Get("Content-Encoding"), address)
	}
	refused := h.do(http.MethodPost, "/api/session", `{"password":"x"}`, nil, "Sec-Fetch-Site", "cross-site")
	assert.Equal(t, http.StatusForbidden, refused.Code)
	assert.Equal(t, "nosniff", refused.Header().Get("X-Content-Type-Options"))
}

func TestACoreWithoutAPageRefusesToStart(t *testing.T) {
	parsed, err := ParsePublicURL("http://localhost:8080")
	require.NoError(t, err)

	_, err = New(Config{
		Logger:    slog.New(slog.NewJSONHandler(io.Discard, nil)),
		PublicURL: parsed,
		Page:      fstest.MapFS{"assets/app.js": {Data: []byte("x")}},
	})
	require.ErrorContains(t, err, "index.html")

	_, err = New(Config{
		Logger:    slog.New(slog.NewJSONHandler(io.Discard, nil)),
		PublicURL: parsed,
		Page:      fstest.MapFS{"index.html": {Data: []byte("x")}, "assets/app.exe": {Data: []byte("x")}},
	})
	require.ErrorContains(t, err, "app.exe")
}
