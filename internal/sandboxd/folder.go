package sandboxd

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

const emptyFolder = `chmod -R u+rwX -- "$1" && find "$1" -mindepth 1 -delete`

func (h *helper) deleteFolder(w http.ResponseWriter, r *http.Request) {
	jobID, err := strconv.ParseInt(r.PathValue("job"), 10, 64)
	if err != nil || !isJob(jobID) {
		http.Error(w, errNotAJob.Error(), http.StatusBadRequest)
		return
	}
	endTurn, err := h.takeTurn(r.Context(), jobID)
	if err != nil {
		return
	}
	defer endTurn()
	if err := h.removeFolder(r.Context(), jobID); err != nil {
		h.config.Logger.Error("folder could not be removed", "job", jobID, "error", err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (h *helper) removeFolder(ctx context.Context, jobID int64) error {
	folder := filepath.Join(h.config.JobsFolder, strconv.FormatInt(jobID, 10))
	if _, err := os.Lstat(folder); errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return fmt.Errorf("look for the job's folder: %w", err)
	}
	empty := exec.CommandContext(ctx, shell, "-c", emptyFolder, shell, folder)
	empty.Dir = "/"
	empty.Env = jobEnvironment(folder, "")
	empty.SysProcAttr = asUser(jobUser(jobID))
	var reason bytes.Buffer
	empty.Stderr = &reason
	err := empty.Run()
	if stopErr := stopUser(jobUser(jobID)); stopErr != nil {
		return errors.Join(err, stopErr)
	}
	if err != nil {
		said := strings.TrimSpace(reason.String())
		if len(said) > maxFileReason {
			said = said[:maxFileReason]
		}
		return fmt.Errorf("the job's folder could not be emptied: %s (%w)", said, err)
	}
	if err := os.Remove(folder); err != nil {
		return fmt.Errorf("remove the job's folder: %w", err)
	}
	return nil
}
