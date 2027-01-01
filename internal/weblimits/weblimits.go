package weblimits

import (
	"encoding/json"
	"errors"
	"fmt"
)

const metaKey = "jamjar/limits"

type Limits struct {
	Results    int `json:"results"`
	Seconds    int `json:"seconds"`
	Characters int `json:"characters"`
}

func (l Limits) Meta() map[string]any {
	return map[string]any{metaKey: l}
}

func From(meta map[string]any) (Limits, error) {
	encoded, err := json.Marshal(meta[metaKey])
	if err != nil {
		return Limits{}, fmt.Errorf("read the call's limits: %w", err)
	}
	var limits Limits
	if err := json.Unmarshal(encoded, &limits); err != nil {
		return Limits{}, fmt.Errorf("read the call's limits: %w", err)
	}
	if limits.Results < 1 || limits.Seconds < 1 || limits.Characters < 1 {
		return Limits{}, errors.New("the call came without its limits")
	}
	return limits, nil
}
