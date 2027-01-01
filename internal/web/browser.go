package web

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/chromedp/cdproto/browser"
	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/cdproto/target"
	"github.com/chromedp/chromedp"
	"github.com/chromedp/chromedp/remote"
)

const (
	PageTimeout = 30 * time.Second

	readTimeout      = 10 * time.Second
	settledEvent     = "networkAlmostIdle"
	everyAddress     = "<-loopback>"
	readPageFunction = `(() => {
  const limit = 200000;
  const links = new Map();
  for (const link of document.querySelectorAll("a[href]")) {
    const text = link.innerText.replace(/\s+/g, " ").trim();
    if (/^https?:/.test(link.href) && text !== "" && !links.has(link.href) && links.size < 500) {
      links.set(link.href, text.slice(0, 200));
    }
  }
  return {
    title: document.title.slice(0, 500),
    address: location.href,
    text: (document.body?.innerText ?? "").slice(0, limit),
    links: [...links].map(([address, text]) => ({ address, text })),
  };
})()`
)

var (
	errDownload   = errors.New("this address starts a download, and files cannot be read yet")
	errOutOfReach = errors.New("this address could not be reached, or it is not on the public internet")

	otherReadableTypes = []string{"application/json", "application/xml", "application/xhtml+xml"}
)

type Link struct {
	Address string `json:"address"`
	Text    string `json:"text"`
}

type Page struct {
	Title   string `json:"title"`
	Address string `json:"address"`
	Text    string `json:"text"`
	Links   []Link `json:"links"`
	Status  int64  `json:"-"`
}

type Browser struct {
	address string
	guard   string
	timeout time.Duration
	turn    chan struct{}
}

func NewBrowser(address, guard string, timeout time.Duration) *Browser {
	return &Browser{address: address, guard: guard, timeout: timeout, turn: make(chan struct{}, 1)}
}

func checkAddress(address string) error {
	parsed, err := url.Parse(address)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return errors.New("an address must be whole and start with http:// or https://")
	}
	return nil
}

func (b *Browser) Read(ctx context.Context, address string) (Page, error) {
	if err := checkAddress(address); err != nil {
		return Page{}, err
	}
	select {
	case b.turn <- struct{}{}:
		defer func() { <-b.turn }()
	case <-ctx.Done():
		return Page{}, ctx.Err()
	}

	ctx, stop := context.WithTimeout(ctx, b.timeout+readTimeout)
	defer stop()
	allocator, leave := remote.NewAllocator(ctx, b.address)
	defer leave()
	tab, closeTab := chromedp.NewContext(allocator, chromedp.WithNewBrowserContext(func(p *target.CreateBrowserContextParams) {
		p.ProxyServer = b.guard
		p.ProxyBypassList = everyAddress
	}))
	defer closeTab()

	visit := newVisit()
	if err := prepare(tab, visit); err != nil {
		return Page{}, fmt.Errorf("open the browser: %w", err)
	}
	if err := visit.open(tab, address, b.timeout); err != nil {
		return Page{}, err
	}
	read, err := chromedp.Run(tab, chromedp.Evaluate[Page](readPageFunction))
	if err != nil {
		return Page{}, fmt.Errorf("read the page: %w", err)
	}
	read.Status = visit.status()
	return read, nil
}

func prepare(tab context.Context, visit *visit) error {
	if err := chromedp.Listen(tab, visit.hear); err != nil {
		return err
	}
	if _, err := chromedp.Call(tab, network.Enable, network.EnableParams{}); err != nil {
		return err
	}
	if _, err := chromedp.Call(tab, page.SetLifecycleEventsEnabled, page.SetLifecycleEventsEnabledParams{Enabled: true}); err != nil {
		return err
	}
	_, err := chromedp.CallBrowser(tab, browser.SetDownloadBehavior, browser.SetDownloadBehaviorParams{
		Behavior:         browser.SetDownloadBehaviorBehaviorDeny,
		BrowserContextID: chromedp.FromContext(tab).BrowserContextID,
	})
	return err
}

type visit struct {
	mutex    sync.Mutex
	frame    cdp.FrameID
	answers  []answer
	settled  map[cdp.LoaderID]bool
	progress chan struct{}
}

type answer struct {
	frame  cdp.FrameID
	loader cdp.LoaderID
	kind   string
	status int64
}

func newVisit() *visit {
	return &visit{settled: map[cdp.LoaderID]bool{}, progress: make(chan struct{}, 1)}
}

func (v *visit) hear(event any) {
	v.mutex.Lock()
	defer v.mutex.Unlock()
	switch event := event.(type) {
	case *network.EventResponseReceived:
		if event.Type != network.ResourceTypeDocument {
			return
		}
		v.answers = append(v.answers, answer{frame: event.FrameID, loader: event.LoaderID, kind: event.Response.MimeType, status: event.Response.Status})
	case *page.EventLifecycleEvent:
		if event.Name != settledEvent {
			return
		}
		v.settled[event.LoaderID] = true
	default:
		return
	}
	select {
	case v.progress <- struct{}{}:
	default:
	}
}

func (v *visit) latest() (answer, bool) {
	v.mutex.Lock()
	defer v.mutex.Unlock()
	for _, given := range slices.Backward(v.answers) {
		if given.frame == v.frame {
			return given, v.settled[given.loader]
		}
	}
	return answer{}, false
}

func (v *visit) status() int64 {
	given, _ := v.latest()
	return given.status
}

func (v *visit) open(tab context.Context, address string, timeout time.Duration) error {
	loading, stop := context.WithTimeout(tab, timeout)
	defer stop()
	opened, err := chromedp.Call(loading, page.Navigate, page.NavigateParams{URL: address})
	switch {
	case errors.Is(loading.Err(), context.DeadlineExceeded):
		return fmt.Errorf("the page did not answer within %d seconds", int(timeout.Seconds()))
	case err != nil:
		return fmt.Errorf("open the page: %w", err)
	case opened.IsDownload:
		return errDownload
	case opened.ErrorText == "net::ERR_TUNNEL_CONNECTION_FAILED":
		return errOutOfReach
	case opened.ErrorText != "":
		return fmt.Errorf("the page could not be opened (%s)", opened.ErrorText)
	}
	v.mutex.Lock()
	v.frame = opened.FrameID
	v.mutex.Unlock()
	for {
		given, settled := v.latest()
		if given.kind != "" && !readable(given.kind) {
			return fmt.Errorf("this address holds a file of type %s, which cannot be read yet", given.kind)
		}
		if settled {
			return nil
		}
		select {
		case <-v.progress:
		case <-loading.Done():
			return tab.Err()
		}
	}
}

func readable(kind string) bool {
	return strings.HasPrefix(kind, "text/") || slices.Contains(otherReadableTypes, kind)
}
