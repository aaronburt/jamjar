package llm

import (
	"context"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/maximhq/bifrost/core/schemas"

	"github.com/aaronburt/jamjar/internal/thinking"
)

const listPatience = 20 * time.Second

type modelID struct {
	provider string
	model    string
}

type levels struct {
	packed thinking.List

	mu     sync.RWMutex
	told   map[string]map[string]thinking.Model
	chosen map[modelID][]string
}

func (c *Client) Thinking(ctx context.Context, id string) (choice thinking.Choice, listFailed error) {
	provider, model, ok := SplitModel(id)
	if !ok {
		return thinking.Choice{}, nil
	}
	if provider == string(schemas.OpenRouter) && !c.levels.wasTold(provider) {
		_, listFailed = c.Models(ctx, provider)
	}
	if found, listed := c.levels.find(provider, model); listed {
		choice = found.Choice()
	}
	return choice, listFailed
}

func ThinkingSetting(modelSetting string) string {
	return modelSetting + "_thinking"
}

func (c *Client) usableLevel(ctx context.Context, id, level string) string {
	if level == "" {
		return ""
	}
	ctx, cancel := context.WithTimeout(ctx, listPatience)
	defer cancel()
	choice, listFailed := c.Thinking(ctx, id)
	if listFailed == nil && !slices.Contains(choice.Levels, level) {
		return ""
	}
	provider, model, _ := SplitModel(id)
	c.levels.use(provider, model, level)
	return level
}

func (l *levels) list(provider string, models []schemas.Model) {
	told := map[string]thinking.Model{}
	for _, model := range models {
		if model.Reasoning == nil {
			continue
		}
		known := thinking.Known(model.Reasoning.SupportedEfforts)
		if len(known) == 0 {
			continue
		}
		found := thinking.Model{Off: slices.Contains(known, thinking.Off) || (model.Reasoning.Mandatory != nil && !*model.Reasoning.Mandatory)}
		found.Levels = slices.DeleteFunc(known, func(level string) bool { return level == thinking.Off })
		if standard := model.Reasoning.DefaultEffort; standard != nil && thinking.IsLevel(*standard) {
			found.Default = *standard
		}
		told[strings.TrimPrefix(model.ID, provider+"/")] = found
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.told == nil {
		l.told = map[string]map[string]thinking.Model{}
	}
	l.told[provider] = told
}

func (l *levels) wasTold(provider string) bool {
	l.mu.RLock()
	defer l.mu.RUnlock()
	_, told := l.told[provider]
	return told
}

func (l *levels) find(provider, model string) (thinking.Model, bool) {
	l.mu.RLock()
	found, told := l.told[provider][model]
	l.mu.RUnlock()
	if told {
		return found, true
	}
	return l.packed.Find(provider, model)
}

func (l *levels) use(provider, model, level string) {
	id := modelID{provider: provider, model: model}
	l.mu.Lock()
	defer l.mu.Unlock()
	if slices.Contains(l.chosen[id], level) {
		return
	}
	if l.chosen == nil {
		l.chosen = map[modelID][]string{}
	}
	l.chosen[id] = append(slices.Clone(l.chosen[id]), level)
}

func (l *levels) capabilities(provider schemas.ModelProvider, model string) *schemas.ModelCapabilities {
	found, _ := l.find(string(provider), model)
	accepted := found.Levels
	if found.Off {
		accepted = append([]string{thinking.Off}, accepted...)
	}
	if len(found.Levels) > 0 || provider != schemas.Gemini {
		l.mu.RLock()
		accepted = slices.Concat(accepted, l.chosen[modelID{provider: string(provider), model: model}])
		l.mu.RUnlock()
	}
	if len(accepted) == 0 || (len(found.Levels) == 0 && provider == schemas.Gemini) {
		return nil
	}
	thinks := true
	return &schemas.ModelCapabilities{SupportsReasoning: &thinks, ReasoningEffortLevels: thinking.Known(accepted)}
}
