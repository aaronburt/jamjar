package sandboxd

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/aaronburt/jamjar/internal/internet"
	"github.com/aaronburt/jamjar/internal/sandbox"
)

const (
	shell              = "/bin/bash"
	runAsJob           = `ulimit -u 150 && umask 077 && exec /bin/bash -c "$1"`
	stopEverything     = "kill -KILL -1"
	stopAttempts       = 100
	stopPause          = 20 * time.Millisecond
	readSize           = 32 << 10
	signalExitCodeBase = 128
	ownPrograms        = ".local"
	ownMachine         = "localhost,127.0.0.1"
)

type runningCommand struct {
	command   *exec.Cmd
	output    *os.File
	user      uint32
	timeout   time.Duration
	maxOutput int
}

func jobUser(jobID int64) uint32 {
	return uint32(firstJobUser + jobID)
}

func asUser(user uint32) *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: user, Gid: user}}
}

func (h *helper) jobFolder(jobID int64) (string, error) {
	folder := filepath.Join(h.config.JobsFolder, strconv.FormatInt(jobID, 10))
	if err := os.Mkdir(folder, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return "", fmt.Errorf("make the job's folder: %w", err)
	}
	user := int(jobUser(jobID))
	if err := os.Chown(folder, user, user); err != nil {
		return "", fmt.Errorf("hand the job's folder to its user: %w", err)
	}
	return folder, nil
}

func jobEnvironment(folder, pass string) []string {
	own := filepath.Join(folder, ownPrograms)
	environment := []string{
		"PATH=" + own + "/bin:/usr/local/bin:/usr/bin:/bin",
		"HOME=" + folder,
		"LANG=C.UTF-8",
		"PIP_BREAK_SYSTEM_PACKAGES=1",
		"PIP_DISABLE_PIP_VERSION_CHECK=1",
		"PIP_NO_CACHE_DIR=1",
		"NPM_CONFIG_PREFIX=" + own,
		"NPM_CONFIG_UPDATE_NOTIFIER=false",
	}
	if pass == "" {
		return environment
	}
	proxy := internet.ProxyAddress(pass)
	return append(environment,
		"http_proxy="+proxy, "https_proxy="+proxy, "HTTP_PROXY="+proxy, "HTTPS_PROXY="+proxy,
		"no_proxy="+ownMachine, "NO_PROXY="+ownMachine, "NODE_USE_ENV_PROXY=1")
}

func (h *helper) start(command sandbox.Command) (*runningCommand, error) {
	user := jobUser(command.JobID)
	folder, err := h.jobFolder(command.JobID)
	if err != nil {
		return nil, err
	}

	output, printed, err := os.Pipe()
	if err != nil {
		return nil, fmt.Errorf("open a pipe for the output: %w", err)
	}
	process := exec.Command(shell, "-c", runAsJob, shell, command.Command)
	process.Dir = folder
	process.Env = jobEnvironment(folder, command.Pass)
	process.Stdout = printed
	process.Stderr = printed
	process.SysProcAttr = asUser(user)
	err = process.Start()
	if closeErr := printed.Close(); err != nil || closeErr != nil {
		return nil, errors.Join(err, closeErr, output.Close())
	}
	return &runningCommand{
		command:   process,
		output:    output,
		user:      user,
		timeout:   time.Duration(command.Seconds) * time.Second,
		maxOutput: h.config.MaxOutput,
	}, nil
}

func (c *runningCommand) finish(ctx context.Context, send func(sandbox.Line)) (sandbox.Line, error) {
	limited, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	ended := make(chan error, 1)
	go func() { ended <- c.command.Wait() }()

	timedOut := false
	stopped := make(chan error, 1)
	go func() {
		select {
		case err := <-ended:
			ended <- err
		case <-limited.Done():
			timedOut = errors.Is(limited.Err(), context.DeadlineExceeded)
		}
		if err := stopUser(c.user); err != nil {
			stopped <- errors.Join(err, c.output.Close())
			return
		}
		err := <-ended
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			err = nil
		}
		stopped <- err
	}()

	cut := c.forward(send)
	if err := <-stopped; err != nil {
		return sandbox.Line{}, err
	}
	if err := c.output.Close(); err != nil {
		return sandbox.Line{}, fmt.Errorf("close the output: %w", err)
	}
	if timedOut {
		return sandbox.Line{TimedOut: true, OutputCut: cut}, nil
	}
	code := exitCode(c.command.ProcessState)
	return sandbox.Line{ExitCode: &code, OutputCut: cut}, nil
}

func exitCode(state *os.ProcessState) int {
	if status, ok := state.Sys().(syscall.WaitStatus); ok && status.Signaled() {
		return signalExitCodeBase + int(status.Signal())
	}
	return state.ExitCode()
}

func (c *runningCommand) forward(send func(sandbox.Line)) (cut bool) {
	buffer := make([]byte, readSize)
	left := c.maxOutput
	var held []byte
	for {
		n, err := c.output.Read(buffer)
		piece := buffer[:n]
		if len(piece) > left {
			piece = piece[:left]
			cut = true
		}
		left -= len(piece)
		held = append(held, piece...)
		if whole := wholeCharacters(held); whole > 0 {
			send(sandbox.Line{Output: string(held[:whole])})
			held = append(held[:0], held[whole:]...)
		}
		if err != nil {
			if len(held) > 0 && !cut {
				send(sandbox.Line{Output: string(held)})
			}
			return cut
		}
	}
}

func wholeCharacters(text []byte) int {
	for back := 1; back < utf8.UTFMax && back <= len(text); back++ {
		start := len(text) - back
		if utf8.RuneStart(text[start]) {
			if !utf8.FullRune(text[start:]) {
				return start
			}
			break
		}
	}
	return len(text)
}

func stopUser(user uint32) error {
	for range stopAttempts {
		stop := exec.Command(shell, "-c", stopEverything)
		stop.Dir = "/"
		stop.Env = []string{}
		stop.SysProcAttr = asUser(user)
		var exit *exec.ExitError
		if err := stop.Run(); err != nil && !errors.As(err, &exit) {
			return fmt.Errorf("stop the processes of user %d: %w", user, err)
		}
		running, err := hasProcesses(user)
		if err != nil {
			return err
		}
		if !running {
			return nil
		}
		time.Sleep(stopPause)
	}
	return fmt.Errorf("user %d still has processes after %d attempts to stop them", user, stopAttempts)
}

func hasProcesses(user uint32) (bool, error) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return false, fmt.Errorf("list processes: %w", err)
	}
	for _, entry := range entries {
		if _, err := strconv.Atoi(entry.Name()); err != nil {
			continue
		}
		status, err := os.ReadFile(filepath.Join("/proc", entry.Name(), "status"))
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ESRCH) {
			continue
		}
		if err != nil {
			return false, fmt.Errorf("read process %s: %w", entry.Name(), err)
		}
		if runsAs(status, user) {
			return true, nil
		}
	}
	return false, nil
}

func runsAs(status []byte, user uint32) bool {
	lines := bufio.NewScanner(bytes.NewReader(status))
	for lines.Scan() {
		if value, found := strings.CutPrefix(lines.Text(), "Uid:"); found {
			owners := strings.Fields(value)
			return len(owners) > 0 && owners[0] == strconv.FormatUint(uint64(user), 10)
		}
	}
	return false
}
