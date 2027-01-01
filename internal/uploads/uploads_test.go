package uploads

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aaronburt/jamjar/internal/sandbox"
	"github.com/aaronburt/jamjar/internal/store"
)

var noon = time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)

type fakeSandbox struct {
	taken   map[string]string
	jobs    []int64
	removed []int64
	refusal error
}

func (f *fakeSandbox) RemoveFolder(_ context.Context, jobID int64) error {
	if f.refusal != nil {
		return f.refusal
	}
	f.removed = append(f.removed, jobID)
	return nil
}

func (f *fakeSandbox) AddFile(_ context.Context, file sandbox.File, content io.Reader) (string, error) {
	if f.refusal != nil {
		return "", f.refusal
	}
	read, err := io.ReadAll(content)
	if err != nil {
		return "", err
	}
	name := "given " + file.Name
	f.taken[name] = string(read)
	f.jobs = append(f.jobs, file.JobID)
	return name, nil
}

type world struct {
	keeper  *Keeper
	store   *store.Store
	sandbox *fakeSandbox
	folder  string
	now     time.Time
}

func newWorld(t *testing.T) *world {
	t.Helper()
	database, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "jamjar.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = database.Close() })
	w := &world{store: database, sandbox: &fakeSandbox{taken: map[string]string{}}, folder: filepath.Join(t.TempDir(), "uploads"), now: noon}
	w.keeper, err = New(Config{Folder: w.folder, Store: database, Sandbox: w.sandbox, Logger: slog.New(slog.DiscardHandler), Now: func() time.Time { return w.now }})
	require.NoError(t, err)
	return w
}

func (w *world) onDisk(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir(w.folder)
	require.NoError(t, err)
	names := []string{}
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

func (w *world) add(t *testing.T, name string) store.File {
	t.Helper()
	file, err := w.keeper.Add(context.Background(), name, strings.NewReader("hello"))
	require.NoError(t, err)
	return file
}

func (w *world) send(t *testing.T, files ...string) store.Message {
	t.Helper()
	_, message, err := w.store.CreateJob(context.Background(), store.NewJob{Title: "one", Model: "openai/test", Message: store.NewMessage{Files: files}}, w.now)
	require.NoError(t, err)
	return message
}

func TestASentFileMovesIntoItsChat(t *testing.T) {
	w := newWorld(t)
	file := w.add(t, "report.pdf")
	assert.Equal(t, int64(5), file.Size)
	assert.Equal(t, []string{file.ID}, w.onDisk(t))
	message := w.send(t, file.ID)

	require.NoError(t, w.keeper.Deliver(context.Background(), message.JobID, message.Files[0]))

	assert.Equal(t, map[string]string{"given report.pdf": "hello"}, w.sandbox.taken)
	assert.Equal(t, []int64{message.JobID}, w.sandbox.jobs)
	assert.Empty(t, w.onDisk(t))
	messages, err := w.store.JobMessages(context.Background(), message.JobID)
	require.NoError(t, err)
	assert.Equal(t, []store.File{{ID: file.ID, Name: "given report.pdf", Size: 5, Delivered: true}}, messages[0].Files)
}

func TestAFileTheSandboxRefusesStaysWaiting(t *testing.T) {
	w := newWorld(t)
	w.sandbox.refusal = errors.New("the disk is full")
	file := w.add(t, "report.pdf")
	message := w.send(t, file.ID)

	require.ErrorContains(t, w.keeper.Deliver(context.Background(), message.JobID, message.Files[0]), "the disk is full")

	assert.Equal(t, []string{file.ID}, w.onDisk(t))
}

func TestAFileOverTheLimitIsNotKept(t *testing.T) {
	w := newWorld(t)
	require.NoError(t, w.store.SetSetting(t.Context(), LargestFile.Setting, "2", noon))
	_, err := w.keeper.Add(context.Background(), "small.bin", io.LimitReader(endless{}, 2*Megabyte))
	require.NoError(t, err)
	_, err = w.keeper.Add(context.Background(), "big.bin", io.LimitReader(endless{}, 2*Megabyte+1))
	require.ErrorIs(t, err, ErrTooLarge)
	assert.Len(t, w.onDisk(t), 1)
}

type endless struct{}

func (endless) Read(into []byte) (int, error) { return len(into), nil }

func TestAnUploadThatBreaksOffIsNotKept(t *testing.T) {
	w := newWorld(t)
	_, err := w.keeper.Add(context.Background(), "half.bin", io.MultiReader(strings.NewReader("half"), iotest.ErrReader(io.ErrUnexpectedEOF)))
	require.ErrorIs(t, err, io.ErrUnexpectedEOF)
	assert.Empty(t, w.onDisk(t))
}

func TestOnlyUnsentFilesCanBeRemoved(t *testing.T) {
	w := newWorld(t)
	sent, unsent := w.add(t, "sent.pdf"), w.add(t, "unsent.pdf")
	w.send(t, sent.ID)

	for id, wanted := range map[string]bool{sent.ID: false, unsent.ID: true, "../jamjar.db": false} {
		removed, err := w.keeper.Remove(context.Background(), id)
		require.NoError(t, err)
		assert.Equal(t, wanted, removed)
	}

	assert.Equal(t, []string{sent.ID}, w.onDisk(t))
}

func TestFilesNeverSentAreCleanedUpADayLater(t *testing.T) {
	w := newWorld(t)
	w.now = time.Now()
	sent := w.add(t, "sent.pdf")
	w.add(t, "unsent.pdf")
	w.send(t, sent.ID)
	require.NoError(t, os.WriteFile(filepath.Join(w.folder, "left over"), nil, 0o600))

	w.now = w.now.Add(23 * time.Hour)
	require.NoError(t, w.keeper.Sweep(context.Background()))
	assert.Len(t, w.onDisk(t), 3)
	w.now = w.now.Add(2 * time.Hour)
	require.NoError(t, w.keeper.Sweep(context.Background()))

	assert.Equal(t, []string{sent.ID}, w.onDisk(t))
}

func TestTheOwnerChoosesHowLongUnsentFilesAreKept(t *testing.T) {
	w := newWorld(t)
	w.now = time.Now()
	w.add(t, "unsent.pdf")
	require.NoError(t, w.store.SetSetting(t.Context(), KeepUnsent.Setting, "48", noon))

	w.now = w.now.Add(47 * time.Hour)
	require.NoError(t, w.keeper.Sweep(t.Context()))
	assert.Len(t, w.onDisk(t), 1)
	w.now = w.now.Add(2 * time.Hour)
	require.NoError(t, w.keeper.Sweep(t.Context()))
	assert.Empty(t, w.onDisk(t))
}

func TestNamesAreMadeSafe(t *testing.T) {
	for given, wanted := range map[string]string{
		"report.pdf":                       "report.pdf",
		"../../etc/passwd":                 "passwd",
		`C:\photos\cat.png`:                "cat.png",
		"two\nlines\x00\u202e.txt":         "twolines.txt",
		"-rf ünïcode 🍓.txt":                "-rf ünïcode 🍓.txt",
		strings.Repeat("é", 200) + ".docx": strings.Repeat("é", 97) + ".docx",
	} {
		name, err := cleanName(given)
		require.NoError(t, err)
		assert.Equal(t, wanted, name)
	}
	for _, given := range []string{"", "..", "folder/", " \n"} {
		_, err := cleanName(given)
		assert.ErrorIs(t, err, ErrName)
	}
}

func TestADeletedChatsFilesAreRemovedAndTheFolderIsTriedAgain(t *testing.T) {
	w := newWorld(t)
	file := w.add(t, "report.pdf")
	jobID := w.send(t, file.ID).JobID
	waiting, _, err := w.store.DeleteJob(t.Context(), jobID)
	require.NoError(t, err)

	require.NoError(t, w.keeper.ChatDeleted(waiting))
	assert.Empty(t, w.onDisk(t))
	w.sandbox.refusal = errors.New("the sandbox is down")
	require.ErrorContains(t, w.keeper.RemoveFolders(t.Context()), "the sandbox is down")
	w.sandbox.refusal = nil
	require.NoError(t, w.keeper.RemoveFolders(t.Context()))
	require.NoError(t, w.keeper.RemoveFolders(t.Context()))

	assert.Equal(t, []int64{jobID}, w.sandbox.removed)
}
