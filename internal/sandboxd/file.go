package sandboxd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/aaronburt/jamjar/internal/sandbox"
)

const (
	fileStopWait  = 5 * time.Second
	maxFileReason = 1 << 10

	saveFile = `
set -euo pipefail
umask 077
mkdir -p uploads
cd -P uploads
half=$(mktemp ./.adding-XXXXXXXX)
trap 'rm -f -- "$half"' EXIT
cat > "$half"
if [[ $(stat --format %s -- "$half") != "$2" ]]; then
  echo "the file did not arrive whole" >&2
  exit 1
fi
name=$1 base=$1 extension= number=2
if [[ $1 == ?*.* ]]; then
  base=${1%.*} extension=.${1##*.}
fi
while [[ -e ./$name || -L ./$name ]]; do
  name=$base-$number$extension
  number=$((number + 1))
done
mv --no-clobber --no-target-directory -- "$half" "./$name"
printf %s "$name"
`
)

func (h *helper) postFile(w http.ResponseWriter, r *http.Request) {
	jobID, err := strconv.ParseInt(r.URL.Query().Get("job_id"), 10, 64)
	if err != nil || !isJob(jobID) {
		http.Error(w, errNotAJob.Error(), http.StatusBadRequest)
		return
	}
	name := r.URL.Query().Get("name")
	if strings.Trim(name, ".") == "" || strings.ContainsAny(name, "/\x00") {
		http.Error(w, "name must be a file's name", http.StatusBadRequest)
		return
	}
	if r.ContentLength < 0 || r.ContentLength > sandbox.MaxFileSize {
		http.Error(w, "the file must say its size and be no larger than 1 GB", http.StatusRequestEntityTooLarge)
		return
	}
	endTurn, err := h.takeTurn(r.Context(), jobID)
	if err != nil {
		return
	}
	defer endTurn()
	name, err = h.saveFile(r.Context(), jobID, name, r.ContentLength, r.Body)
	if err != nil {
		h.config.Logger.Error("file could not be added", "job", jobID, "error", err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(sandbox.AddedFile{Name: name}); err != nil {
		h.config.Logger.Error("file's name could not be sent", "job", jobID, "error", err)
	}
}

func (h *helper) saveFile(ctx context.Context, jobID int64, name string, size int64, content io.Reader) (string, error) {
	folder, err := h.jobFolder(jobID)
	if err != nil {
		return "", err
	}
	save := exec.CommandContext(ctx, shell, "-c", saveFile, shell, name, strconv.FormatInt(size, 10))
	save.WaitDelay = fileStopWait
	save.Dir = folder
	save.Env = jobEnvironment(folder, "")
	save.SysProcAttr = asUser(jobUser(jobID))
	save.Stdin = content
	var saved, reason bytes.Buffer
	save.Stdout, save.Stderr = &saved, &reason
	err = save.Run()
	if stopErr := stopUser(jobUser(jobID)); stopErr != nil {
		return "", errors.Join(err, stopErr)
	}
	if err != nil {
		said := strings.TrimSpace(reason.String())
		if len(said) > maxFileReason {
			said = said[:maxFileReason]
		}
		return "", fmt.Errorf("the file could not be saved: %s (%w)", said, err)
	}
	return saved.String(), nil
}
