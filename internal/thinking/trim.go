package thinking

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"regexp"
	"slices"
)

const (
	Source = "https://getbifrost.ai/datasheet/model-parameters"

	maxSource   = 64 << 20
	fewestKept  = 500
	maxNameSize = 200
)

var (
	namePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/@+-]*$`)

	theirNames = map[string]string{"fireworks_ai": "fireworks", "cohere_chat": "cohere", "hosted_vllm": "vllm"}
)

type sourceRow struct {
	Provider string            `json:"provider"`
	Supports *bool             `json:"supports_reasoning"`
	Levels   []string          `json:"reasoning_effort_levels"`
	Renames  map[string]string `json:"reasoning_effort_renames"`
	Disable  *bool             `json:"supports_reasoning_disable"`
	Default  string            `json:"default_reasoning_effort"`
}

func Trim(source io.Reader, supported []string) (List, error) {
	raw, err := io.ReadAll(io.LimitReader(source, maxSource+1))
	if err != nil {
		return List{}, fmt.Errorf("read the source: %w", err)
	}
	if len(raw) > maxSource {
		return List{}, fmt.Errorf("the source is over %d MB", maxSource>>20)
	}
	var rows map[string]json.RawMessage
	if err := json.Unmarshal(raw, &rows); err != nil {
		return List{}, fmt.Errorf("the source is not a JSON object of models: %w", err)
	}
	list := List{Source: Source, SourceHash: Hash(raw), Providers: map[string]map[string]Model{}}
	for _, name := range slices.Sorted(maps.Keys(rows)) {
		var row sourceRow
		if json.Unmarshal(rows[name], &row) != nil {
			continue
		}
		provider := row.Provider
		if ours, renamed := theirNames[provider]; renamed {
			provider = ours
		}
		plain := plainName(row.Provider, name)
		if !slices.Contains(supported, provider) || !isName(plain) || !row.thinks() {
			continue
		}
		model := row.model()
		if kept, twice := list.Providers[provider][plain]; twice && len(kept.Levels) >= len(model.Levels) {
			continue
		}
		if list.Providers[provider] == nil {
			list.Providers[provider] = map[string]Model{}
		}
		list.Providers[provider][plain] = model
	}
	return list, nil
}

func (r sourceRow) thinks() bool {
	if r.Supports != nil {
		return *r.Supports
	}
	return len(Known(r.Levels)) > 0
}

func (r sourceRow) model() Model {
	levels := Known(r.Levels)
	_, renamed := r.Renames[Off]
	refused := renamed || (r.Disable != nil && !*r.Disable)
	model := Model{Off: !refused && (slices.Contains(levels, Off) || (r.Disable != nil && *r.Disable))}
	for _, level := range levels {
		if level != Off {
			model.Levels = append(model.Levels, level)
		}
	}
	if IsLevel(r.Default) {
		model.Default = r.Default
	}
	return model
}

func isName(name string) bool {
	return len(name) <= maxNameSize && namePattern.MatchString(name)
}

func (l List) Size() int {
	size := 0
	for _, models := range l.Providers {
		size += len(models)
	}
	return size
}

func (l List) CheckAgainst(current List) error {
	size, before := l.Size(), current.Size()
	switch {
	case size < fewestKept:
		return fmt.Errorf("only %d thinking models are left, which is too few to trust", size)
	case size*2 < before:
		return fmt.Errorf("the list shrank from %d to %d thinking models", before, size)
	case l.SourceHash == "":
		return errors.New("the source has no hash")
	}
	return nil
}

func (l List) Write() ([]byte, error) {
	var file bytes.Buffer
	encode := func(value any) error {
		encoded, err := json.Marshal(value)
		file.Write(encoded)
		return err
	}
	file.WriteString("{\n\"source\": ")
	if err := encode(l.Source); err != nil {
		return nil, err
	}
	file.WriteString(",\n\"source_sha256\": ")
	if err := encode(l.SourceHash); err != nil {
		return nil, err
	}
	file.WriteString(",\n\"providers\": {")
	for place, provider := range slices.Sorted(maps.Keys(l.Providers)) {
		if place > 0 {
			file.WriteString(",")
		}
		file.WriteString("\n")
		if err := encode(provider); err != nil {
			return nil, err
		}
		file.WriteString(": {")
		for place, name := range slices.Sorted(maps.Keys(l.Providers[provider])) {
			if place > 0 {
				file.WriteString(",")
			}
			file.WriteString("\n  ")
			if err := encode(name); err != nil {
				return nil, err
			}
			file.WriteString(": ")
			if err := encode(l.Providers[provider][name]); err != nil {
				return nil, err
			}
		}
		file.WriteString("\n}")
	}
	file.WriteString("\n}\n}\n")
	return file.Bytes(), nil
}
