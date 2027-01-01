package web_test

import (
	"bufio"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aaronburt/jamjar/internal/web"
)

const browserVariable = "JAMJAR_CHROMIUM"

func startBrowser(t *testing.T) string {
	t.Helper()
	program := os.Getenv(browserVariable)
	if program == "" {
		t.Skipf("no browser: set %s to a Chromium program", browserVariable)
	}
	command := exec.Command(program, "--headless", "--no-sandbox", "--remote-debugging-port=0", "--user-data-dir="+t.TempDir())
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	output, err := command.StderrPipe()
	require.NoError(t, err)
	require.NoError(t, command.Start())
	everyProcessEnded := make(chan struct{})
	t.Cleanup(func() {
		assert.NoError(t, syscall.Kill(-command.Process.Pid, syscall.SIGKILL))
		<-everyProcessEnded
		_ = command.Wait()
	})
	listening := regexp.MustCompile(`ws://(127\.0\.0\.1:\d+)/`)
	lines := bufio.NewScanner(output)
	for lines.Scan() {
		if found := listening.FindStringSubmatch(lines.Text()); found != nil {
			go func() {
				defer close(everyProcessEnded)
				_, _ = io.Copy(io.Discard, output)
			}()
			return "http://" + found[1]
		}
	}
	close(everyProcessEnded)
	t.Fatal("the browser did not start")
	return ""
}

func html(body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprintf(w, "<!doctype html><title>Jam</title><body>%s</body>", body)
	}
}

func TestPagesAreReadInARealBrowser(t *testing.T) {
	var privateVisits, cookieSeen atomic.Int64
	private := startSite(t, privateHost, false, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { privateVisits.Add(1) }))

	pages := http.NewServeMux()
	pages.HandleFunc("/late", html(`<p>Loading</p><script>fetch("/words").then(r => r.text()).then(words => { document.body.innerHTML = "<p>" + words + "</p><p hidden>secret</p><a href='/next'>Next page</a>" })</script>`))
	pages.HandleFunc("/words", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("Written by a script")) })
	pages.Handle("/moved", http.RedirectHandler("/late", http.StatusFound))
	pages.HandleFunc("/script-moved", html(`<script>location.replace("/late")</script>`))
	pages.HandleFunc("/cookie", func(w http.ResponseWriter, r *http.Request) {
		if len(r.Cookies()) > 0 {
			cookieSeen.Add(1)
		}
		http.SetCookie(w, &http.Cookie{Name: "seen", Value: "yes", MaxAge: 3600})
		html("Cookie page")(w, r)
	})
	pages.HandleFunc("/gone", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte("Nothing here"))
	})
	pages.HandleFunc("/file", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Disposition", `attachment; filename="a.zip"`)
		_, _ = w.Write([]byte("PK"))
	})
	pages.HandleFunc("/paper", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/pdf")
		_, _ = w.Write([]byte("%PDF-1.4"))
	})
	pages.HandleFunc("/busy", html(`Always busy<script>setInterval(() => fetch("/words"), 50)</script>`))
	pages.HandleFunc("/silent", func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() })
	pages.Handle("/to-private", http.RedirectHandler(private, http.StatusFound))
	pages.HandleFunc("/pulls-private", html(fmt.Sprintf(`Pulls<img src="%[1]s"><iframe src="%[1]s"></iframe><script>fetch("%[1]s", {mode: "no-cors"}).catch(() => {})</script>`, private)))
	site := startSite(t, publicHost, false, pages)

	guard := startGuard(t)
	browser := startBrowser(t)
	reader := web.NewBrowser(browser, guard)

	read := func(t *testing.T, address string) web.Page {
		t.Helper()
		page, err := reader.Read(t.Context(), address, 3*time.Second)
		require.NoError(t, err)
		return page
	}
	for _, path := range []string{"/late", "/moved", "/script-moved"} {
		t.Run("text written by scripts"+path, func(t *testing.T) {
			page := read(t, site+path)
			assert.Equal(t, "Jam", page.Title)
			assert.Equal(t, site+"/late", page.Address)
			assert.Contains(t, page.Text, "Written by a script")
			assert.NotContains(t, page.Text, "secret")
			assert.Equal(t, []web.Link{{Address: site + "/next", Text: "Next page"}}, page.Links)
			assert.EqualValues(t, http.StatusOK, page.Status)
		})
	}
	t.Run("nothing is remembered between pages", func(t *testing.T) {
		read(t, site+"/cookie")
		read(t, site+"/cookie")
		assert.Zero(t, cookieSeen.Load())
	})
	t.Run("an error page", func(t *testing.T) {
		page := read(t, site+"/gone")
		assert.EqualValues(t, http.StatusNotFound, page.Status)
		assert.Equal(t, "Nothing here", strings.TrimSpace(page.Text))
	})
	t.Run("a page that never goes quiet is read when its time is up", func(t *testing.T) {
		started := time.Now()
		assert.Contains(t, read(t, site+"/busy").Text, "Always busy")
		assert.Less(t, time.Since(started), 5*time.Second)
	})
	for path, want := range map[string]string{
		"/file":   "starts a download",
		"/paper":  "cannot be read yet",
		"/silent": "did not answer within 3 seconds",
	} {
		t.Run("cannot be read"+path, func(t *testing.T) {
			_, err := reader.Read(t.Context(), site+path, 3*time.Second)
			assert.ErrorContains(t, err, want)
		})
	}
	t.Run("private addresses are out of reach", func(t *testing.T) {
		for _, address := range []string{private, site + "/to-private", strings.Replace(private, privateHost, "localhost", 1)} {
			page := read(t, address)
			assert.GreaterOrEqual(t, page.Status, int64(http.StatusForbidden), address)
		}
		assert.Contains(t, read(t, site+"/pulls-private").Text, "Pulls")
		assert.Zero(t, privateVisits.Load())

		_, err := reader.Read(t.Context(), strings.Replace(private, "http://", "https://", 1), 3*time.Second)
		assert.ErrorContains(t, err, "not on the public internet")
	})
	t.Run("only whole web addresses", func(t *testing.T) {
		for _, address := range []string{"file:///etc/passwd", "chrome://version", "javascript:alert(1)", "example.com", "http://"} {
			_, err := reader.Read(t.Context(), address, 3*time.Second)
			assert.ErrorContains(t, err, "must be whole")
		}
	})
}
