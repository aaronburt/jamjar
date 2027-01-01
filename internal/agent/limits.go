package agent

const OwnerNameSetting = "owner_name"

type Limit struct {
	Setting string
	Start   int
	Least   int
	Most    int
}

var (
	JobsAtOnce = Limit{Setting: "jobs_at_once", Start: 3, Least: 1, Most: 10}
	PauseAfter = Limit{Setting: "pause_after", Start: 50, Least: 10, Most: 500}
)
