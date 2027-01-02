package agent

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/aaronburt/jamjar/internal/internet"
	"github.com/aaronburt/jamjar/internal/outside"
	"github.com/aaronburt/jamjar/internal/store"
)

const (
	notASiteResult     = "%q is not a website's name. Give the name alone, such as github.com."
	ownSiteResult      = "That is JamJar's own address, which never opens to commands."
	siteOpenResult     = "%s is already open to commands in this chat."
	siteOpenedResult   = "%s is open to commands in this chat now."
	sitesClosedResult  = "This chat is not on the internet level that opens single websites."
	siteDescription    = "Open one website to the commands in this chat, for when the work needs more than pip and npm. Name it exactly, such as github.com. Its other names, such as codeload.github.com, are opened separately."
	siteParametersJSON = `{"type":"object","properties":{"site":{"type":"string","description":"The website's name alone, such as github.com."},"reason":{"type":"string","description":"Why the owner's request needs this site, in plain words and under 80 characters. A checker reads it, and the owner sees it as this step's line."}},"required":["site","reason"]}`
)

type SiteStore interface {
	Internet(ctx context.Context, jobID int64) (internet.Access, error)
	OpenSite(ctx context.Context, jobID int64, site string) (bool, error)
}

type ChangedJobs interface {
	JobChanged(ctx context.Context, jobID int64)
}

func OpenSiteTool(sites SiteStore, changed ChangedJobs) Tool {
	return Tool{
		Name:        outside.SiteTool,
		Description: siteDescription,
		Parameters:  json.RawMessage(siteParametersJSON),
		Run: func(ctx context.Context, jobID int64, arguments json.RawMessage, _ func(string)) (Result, error) {
			site := siteIn(arguments)
			opened, err := sites.OpenSite(ctx, jobID, site)
			if err != nil {
				return Result{}, err
			}
			if !opened {
				return Result{Output: sitesClosedResult, Failed: true}, nil
			}
			changed.JobChanged(ctx, jobID)
			return Result{Output: fmt.Sprintf(siteOpenedResult, site)}, nil
		},
	}
}

func siteIn(arguments json.RawMessage) string {
	var input struct {
		Site string `json:"site"`
	}
	if err := json.Unmarshal(arguments, &input); err != nil {
		return ""
	}
	site, _ := internet.Split(input.Site, "")
	return site
}

func (r *Runner) opensSites(ctx context.Context, job store.Job) (bool, error) {
	if !job.Commands || job.Internet != internet.Limited {
		return false, nil
	}
	return r.webOn(ctx, job)
}

func (r *Runner) openSite(ctx context.Context, message store.Message, job store.Job, tool Tool, call toolCall) (result Result, asking bool, err error) {
	refused := func(words string) (Result, bool, error) { return Result{Output: words, Failed: true}, false, nil }
	if !job.Commands || job.Internet != internet.Limited {
		return refused(sitesClosedResult)
	}
	webOn, err := r.webOn(ctx, job)
	if err != nil {
		return Result{}, false, err
	}
	if !webOn {
		return refused(webOffResult)
	}
	if call.invalid {
		return refused(badArgumentsResult)
	}
	reason, _, err := outside.SplitReason(call.Arguments)
	if err != nil {
		return refused(missingReasonResult)
	}
	site := siteIn(call.Arguments)
	switch {
	case !internet.IsSite(site):
		return refused(fmt.Sprintf(notASiteResult, site))
	case site == r.ownSite:
		return refused(ownSiteResult)
	case (internet.Access{Level: job.Internet, Sites: job.OpenedSites}).Opens(site, "443"):
		return Result{Output: fmt.Sprintf(siteOpenResult, site)}, false, nil
	}
	arguments, err := json.Marshal(map[string]string{"site": site})
	if err != nil {
		return Result{}, false, err
	}
	return r.checked(ctx, message, job, store.Check{
		CallID: call.ID, Server: outside.ServerSandbox, Tool: tool.Name, Arguments: string(arguments), Reason: reason,
	}, func(check store.Check) (Result, error) { return r.runCheckedCommand(ctx, check, func(string) {}) })
}
