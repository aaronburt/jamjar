package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"time"

	"github.com/aaronburt/jamjar/internal/llm"
	"github.com/aaronburt/jamjar/internal/thinking"
)

const (
	folder  = "internal/thinking"
	timeout = 2 * time.Minute
)

func main() {
	if err := update(context.Background(), thinking.Source, folder); err != nil {
		fmt.Fprintln(os.Stderr, "the list was left as it was:", err)
		os.Exit(1)
	}
}

func update(ctx context.Context, source, folder string) error {
	current, err := thinking.Load()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, source, nil)
	if err != nil {
		return err
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error {
		return errors.New("the source sent us to another address")
	}}
	answer, err := client.Do(request)
	if err != nil {
		return err
	}
	defer func() { _ = answer.Body.Close() }()
	if answer.StatusCode != http.StatusOK {
		return fmt.Errorf("the source answered %s", answer.Status)
	}
	list, err := thinking.Trim(answer.Body, llm.Supported())
	if err != nil {
		return err
	}
	if err := list.CheckAgainst(current); err != nil {
		return err
	}
	if reflect.DeepEqual(list.Providers, current.Providers) {
		return nil
	}
	return save(list, folder)
}

func save(list thinking.List, folder string) error {
	file, err := list.Write()
	if err != nil {
		return err
	}
	hash := thinking.Hash(file) + "  list.json\n"
	if _, err := thinking.Read(file, hash); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(folder, "list.json"), file, 0o644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(folder, "list.sha256"), []byte(hash), 0o644)
}
