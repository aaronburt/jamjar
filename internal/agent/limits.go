package agent

import "github.com/aaronburt/jamjar/internal/store"

const (
	OwnerNameSetting   = "owner_name"
	ServiceNameSetting = "service_name"
	defaultServiceName = "JamJar"
)

type Limit = store.Limit

var (
	JobsAtOnce = Limit{Setting: "jobs_at_once", Start: 3, Least: 1, Most: 10}
	PauseAfter = Limit{Setting: "pause_after", Start: 50, Least: 10, Most: 500}
)
