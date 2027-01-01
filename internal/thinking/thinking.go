package thinking

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

const (
	Off     = "none"
	Minimal = "minimal"
	Low     = "low"
	Medium  = "medium"
	High    = "high"
	XHigh   = "xhigh"
	Max     = "max"
)

var (
	ladder  = []string{Off, Minimal, Low, Medium, High, XHigh, Max}
	assumed = []string{Low, Medium, High}

	ErrHash = errors.New("the list of thinking levels does not match its hash")

	//go:embed list.json
	listFile []byte
	//go:embed list.sha256
	listHash string
)

type Choice struct {
	Levels  []string
	Default string
}

type Model struct {
	Levels  []string `json:"levels,omitempty"`
	Off     bool     `json:"off,omitempty"`
	Default string   `json:"default,omitempty"`
}

type List struct {
	Source     string                      `json:"source"`
	SourceHash string                      `json:"source_sha256"`
	Providers  map[string]map[string]Model `json:"providers"`
}

func Load() (List, error) {
	return Read(listFile, listHash)
}

func Read(file []byte, hash string) (List, error) {
	wanted, _, _ := strings.Cut(strings.TrimSpace(hash), " ")
	if Hash(file) != wanted {
		return List{}, ErrHash
	}
	decoder := json.NewDecoder(bytes.NewReader(file))
	decoder.DisallowUnknownFields()
	var list List
	if err := decoder.Decode(&list); err != nil {
		return List{}, fmt.Errorf("read the list of thinking levels: %w", err)
	}
	for provider, models := range list.Providers {
		for name, model := range models {
			if !isName(name) || !slices.Equal(model.Levels, Known(model.Levels)) || slices.Contains(model.Levels, Off) || (model.Default != "" && !IsLevel(model.Default)) {
				return List{}, fmt.Errorf("read the list of thinking levels: %s/%s is not usable", provider, name)
			}
		}
	}
	return list, nil
}

func Hash(file []byte) string {
	sum := sha256.Sum256(file)
	return hex.EncodeToString(sum[:])
}

func IsLevel(level string) bool {
	return slices.Contains(ladder, level)
}

func Known(levels []string) []string {
	var known []string
	for _, level := range ladder {
		if slices.Contains(levels, level) {
			known = append(known, level)
		}
	}
	return known
}

func (l List) Find(provider, model string) (Model, bool) {
	found, listed := l.Providers[provider][plainName(provider, model)]
	return found, listed
}

func (m Model) Choice() Choice {
	levels := m.Levels
	if len(levels) == 0 {
		levels = assumed
	}
	if m.Off {
		levels = append([]string{Off}, levels...)
	}
	return Choice{Levels: slices.Clone(levels), Default: m.Default}
}

func plainName(provider, model string) string {
	return strings.ToLower(strings.TrimPrefix(model, provider+"/"))
}
