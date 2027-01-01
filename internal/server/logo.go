package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"image/png"
	"net/http"
)

const (
	logoSetting  = "logo"
	logoAddress  = "/api/logo"
	largestLogo  = 256
	maxLogoBytes = 512 << 10
)

func addressOfLogo(stored string) string {
	if stored == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(stored))
	return logoAddress + "?v=" + hex.EncodeToString(sum[:8])
}

func (s *server) getLogo(w http.ResponseWriter, r *http.Request) {
	stored, _, err := s.store.Setting(r.Context(), logoSetting)
	if err != nil {
		s.writeInternalError(w, r, err)
		return
	}
	if stored == "" {
		s.writeError(w, r, http.StatusNotFound, "logo_not_found", "JamJar has no logo of its owner's.")
		return
	}
	picture, err := base64.StdEncoding.DecodeString(stored)
	if err != nil {
		s.writeInternalError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	if _, err := w.Write(picture); err != nil {
		s.logger.ErrorContext(r.Context(), "write response failed", "error", err)
	}
}

func (s *server) putLogo(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Picture []byte `json:"picture"`
	}
	if !s.readJSONUpTo(w, r, &request, maxLogoBytes) {
		return
	}
	clean, ok := redrawnLogo(request.Picture)
	if !ok {
		s.writeError(w, r, http.StatusBadRequest, "invalid_request", "picture must be a PNG of at most 256 by 256 pixels, in base64.")
		return
	}
	s.keepLogo(w, r, base64.StdEncoding.EncodeToString(clean))
}

func (s *server) deleteLogo(w http.ResponseWriter, r *http.Request) {
	s.keepLogo(w, r, "")
}

func (s *server) keepLogo(w http.ResponseWriter, r *http.Request, logo string) {
	if err := s.store.SetSetting(r.Context(), logoSetting, logo, s.now()); err != nil {
		s.writeInternalError(w, r, err)
		return
	}
	s.writeSettings(w, r)
}

func redrawnLogo(given []byte) ([]byte, bool) {
	size, err := png.DecodeConfig(bytes.NewReader(given))
	if err != nil || size.Width > largestLogo || size.Height > largestLogo {
		return nil, false
	}
	picture, err := png.Decode(bytes.NewReader(given))
	if err != nil {
		return nil, false
	}
	var redrawn bytes.Buffer
	if err := png.Encode(&redrawn, picture); err != nil {
		return nil, false
	}
	return redrawn.Bytes(), true
}
