package agent

import "github.com/aaronburt/jamjar/internal/store"

const (
	OwnerNameSetting   = "owner_name"
	ServiceNameSetting = "service_name"
	AgentNameSetting   = "agent_name"
	ReplyStyleSetting  = "reply_style"
	RepliesVisual      = "visual"
	RepliesText        = "text"
	defaultAgentName   = "Jammy"
)

type Limit = store.Limit

var (
	JobsAtOnce     = Limit{Setting: "jobs_at_once", Start: 3, Least: 1, Most: 10}
	PauseAfter     = Limit{Setting: "pause_after", Start: 50, Least: 10, Most: 500}
	ReplyLength    = Limit{Setting: "reply_length", Start: 8192, Least: 1024, Most: 128000}
	Retries        = Limit{Setting: "retries", Start: 3, Least: 0, Most: 10}
	StepOutput     = Limit{Setting: "step_output", Start: 32000, Least: 4000, Most: 200000}
	CommandSeconds = Limit{Setting: "command_seconds", Start: 120, Least: 10, Most: 3600}
	AskAfter       = Limit{Setting: "ask_after_refusals", Start: 2, Least: 1, Most: 5}
)
