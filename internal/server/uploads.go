package server

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/aaronburt/jamjar/internal/store"
	"github.com/aaronburt/jamjar/internal/uploads"
)

type fileJSON struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Size  int64  `json:"size"`
	Added bool   `json:"added"`
}

func toFileJSON(file store.File) fileJSON {
	return fileJSON{ID: file.ID, Name: file.Name, Size: file.Size, Added: file.Delivered}
}

func (s *server) postUpload(w http.ResponseWriter, r *http.Request) {
	largest, err := s.store.Limit(r.Context(), uploads.LargestFile)
	if err != nil {
		s.writeInternalError(w, r, err)
		return
	}
	if r.ContentLength > int64(largest)*uploads.Megabyte {
		s.writeFileTooLarge(w, r, largest)
		return
	}
	file, err := s.files.Add(r.Context(), r.URL.Query().Get("name"), r.Body)
	switch {
	case errors.Is(err, uploads.ErrTooLarge):
		s.writeFileTooLarge(w, r, largest)
	case errors.Is(err, uploads.ErrName):
		s.writeError(w, r, http.StatusBadRequest, "invalid_request", "The file has no usable name.")
	case err != nil:
		s.writeInternalError(w, r, err)
	default:
		s.writeJSON(w, r, http.StatusCreated, struct {
			File fileJSON `json:"file"`
		}{toFileJSON(file)})
	}
}

func (s *server) deleteUpload(w http.ResponseWriter, r *http.Request) {
	removed, err := s.files.Remove(r.Context(), r.PathValue("id"))
	if err != nil {
		s.writeInternalError(w, r, err)
		return
	}
	if !removed {
		s.writeError(w, r, http.StatusNotFound, "file_not_found", "There is no file waiting to be sent with this id.")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) writeFileTooLarge(w http.ResponseWriter, r *http.Request, largest int) {
	s.writeError(w, r, http.StatusRequestEntityTooLarge, "file_too_large", fmt.Sprintf("A file can be up to %d MB.", largest))
}

func (s *server) writeFileMissing(w http.ResponseWriter, r *http.Request) {
	s.writeError(w, r, http.StatusConflict, "file_not_found", "One of the added files is no longer waiting. Add it again.")
}
