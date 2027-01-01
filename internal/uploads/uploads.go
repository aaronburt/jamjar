package uploads

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
	"uuid"

	"github.com/aaronburt/jamjar/internal/sandbox"
	"github.com/aaronburt/jamjar/internal/store"
)

const (
	Megabyte = 1_000_000

	sweepEvery   = time.Hour
	removeWait   = 5 * time.Minute
	maxNameBytes = 200
	maxExtension = 20
)

var (
	LargestFile     = store.Limit{Setting: "largest_file_mb", Start: 100, Least: 1, Most: sandbox.MaxFileSize / Megabyte}
	FilesPerMessage = store.Limit{Setting: "files_per_message", Start: 20, Least: 1, Most: 100}
	KeepUnsent      = store.Limit{Setting: "keep_unsent_hours", Start: 24, Least: 1, Most: 720}

	ErrTooLarge = errors.New("the file is over the largest size")
	ErrName     = errors.New("the file has no usable name")
)

type Store interface {
	store.Settings
	AddFile(ctx context.Context, file store.File, at time.Time) error
	DeleteUnsentFile(ctx context.Context, id string) (bool, error)
	DeleteUnsentFilesBefore(ctx context.Context, before time.Time) error
	WaitingFiles(ctx context.Context) (map[string]bool, error)
	FileDelivered(ctx context.Context, id, name string) error
	FoldersToRemove(ctx context.Context) ([]int64, error)
	FolderRemoved(ctx context.Context, jobID int64) error
}

type Sandbox interface {
	AddFile(ctx context.Context, file sandbox.File, content io.Reader) (name string, err error)
	RemoveFolder(ctx context.Context, jobID int64) error
}

type Config struct {
	Folder  string
	Store   Store
	Sandbox Sandbox
	Logger  *slog.Logger
	Now     func() time.Time
}

type Keeper struct {
	config Config
	wake   chan struct{}
}

func New(config Config) (*Keeper, error) {
	if err := os.MkdirAll(config.Folder, 0o700); err != nil {
		return nil, fmt.Errorf("make the folder for added files: %w", err)
	}
	return &Keeper{config: config, wake: make(chan struct{}, 1)}, nil
}

func (k *Keeper) path(id string) string {
	return filepath.Join(k.config.Folder, id)
}

func (k *Keeper) Add(ctx context.Context, name string, content io.Reader) (added store.File, err error) {
	if name, err = cleanName(name); err != nil {
		return store.File{}, err
	}
	id := uuid.NewV7().String()
	defer func() {
		if err != nil {
			err = errors.Join(err, k.forget(id))
		}
	}()
	largest, err := LargestFile.In(ctx, k.config.Store)
	if err != nil {
		return store.File{}, err
	}
	size, err := k.write(id, content, int64(largest)*Megabyte)
	if err != nil {
		return store.File{}, err
	}
	file := store.File{ID: id, Name: name, Size: size}
	return file, k.config.Store.AddFile(ctx, file, k.config.Now())
}

func (k *Keeper) write(id string, content io.Reader, most int64) (size int64, err error) {
	file, err := os.OpenFile(k.path(id), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return 0, fmt.Errorf("save an added file: %w", err)
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	size, err = io.Copy(file, http.MaxBytesReader(nil, io.NopCloser(content), most))
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return 0, ErrTooLarge
	}
	if err != nil {
		return 0, fmt.Errorf("save an added file: %w", err)
	}
	return size, nil
}

func (k *Keeper) Remove(ctx context.Context, id string) (bool, error) {
	removed, err := k.config.Store.DeleteUnsentFile(ctx, id)
	if err != nil || !removed {
		return false, err
	}
	return true, k.forget(id)
}

func (k *Keeper) ChatDeleted(waitingFiles []string) error {
	select {
	case k.wake <- struct{}{}:
	default:
	}
	var failures error
	for _, id := range waitingFiles {
		failures = errors.Join(failures, k.forget(id))
	}
	return failures
}

func (k *Keeper) Deliver(ctx context.Context, jobID int64, file store.File) (err error) {
	waiting, err := os.Open(k.path(file.ID))
	if err != nil {
		return fmt.Errorf("open an added file: %w", err)
	}
	defer func() { err = errors.Join(err, waiting.Close()) }()
	name, err := k.config.Sandbox.AddFile(ctx, sandbox.File{JobID: jobID, Name: file.Name, Size: file.Size}, waiting)
	if err != nil {
		return err
	}
	if err := k.config.Store.FileDelivered(ctx, file.ID, name); err != nil {
		return err
	}
	return k.forget(file.ID)
}

func (k *Keeper) forget(id string) error {
	if err := os.Remove(k.path(id)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("remove an added file: %w", err)
	}
	return nil
}

func (k *Keeper) Run(ctx context.Context) {
	ticker := time.NewTicker(sweepEvery)
	defer ticker.Stop()
	for {
		if err := k.Sweep(ctx); err != nil && ctx.Err() == nil {
			k.config.Logger.ErrorContext(ctx, "files that were never sent could not be cleaned up", "error", err)
		}
		if err := k.RemoveFolders(ctx); err != nil && ctx.Err() == nil {
			k.config.Logger.ErrorContext(ctx, "the files of a deleted chat could not be removed and will be tried again", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-k.wake:
		}
	}
}

func (k *Keeper) RemoveFolders(ctx context.Context) error {
	jobIDs, err := k.config.Store.FoldersToRemove(ctx)
	if err != nil {
		return err
	}
	var failures error
	for _, jobID := range jobIDs {
		failures = errors.Join(failures, k.removeFolder(ctx, jobID))
	}
	return failures
}

func (k *Keeper) removeFolder(ctx context.Context, jobID int64) error {
	limited, cancel := context.WithTimeout(ctx, removeWait)
	defer cancel()
	if err := k.config.Sandbox.RemoveFolder(limited, jobID); err != nil {
		return err
	}
	return k.config.Store.FolderRemoved(ctx, jobID)
}

func (k *Keeper) Sweep(ctx context.Context) error {
	hours, err := KeepUnsent.In(ctx, k.config.Store)
	if err != nil {
		return err
	}
	before := k.config.Now().Add(-time.Duration(hours) * time.Hour)
	if err := k.config.Store.DeleteUnsentFilesBefore(ctx, before); err != nil {
		return err
	}
	waiting, err := k.config.Store.WaitingFiles(ctx)
	if err != nil {
		return err
	}
	entries, err := os.ReadDir(k.config.Folder)
	if err != nil {
		return fmt.Errorf("list added files: %w", err)
	}
	var failures error
	for _, entry := range entries {
		if waiting[entry.Name()] {
			continue
		}
		info, err := entry.Info()
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			failures = errors.Join(failures, err)
			continue
		}
		if info.ModTime().Before(before) {
			failures = errors.Join(failures, k.forget(entry.Name()))
		}
	}
	return failures
}

func cleanName(name string) (string, error) {
	name = name[strings.LastIndexAny(name, `/\`)+1:]
	name = strings.TrimSpace(strings.Map(func(character rune) rune {
		if character == utf8.RuneError || !unicode.IsPrint(character) {
			return -1
		}
		return character
	}, name))
	if strings.Trim(name, ".") == "" {
		return "", ErrName
	}
	if len(name) <= maxNameBytes {
		return name, nil
	}
	extension := filepath.Ext(name)
	if len(extension) > maxExtension {
		extension = ""
	}
	return strings.ToValidUTF8(name[:maxNameBytes-len(extension)], "") + extension, nil
}
