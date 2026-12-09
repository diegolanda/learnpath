package web

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/diegolanda/learnpath/internal/app"
)

const maxResumeUpload = 1 << 20

func (s *Server) importResumeForm(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxResumeUpload)
	err := r.ParseMultipartForm(maxResumeUpload)
	if err != nil {
		err = bodyError(err)
	}
	if errors.Is(err, errTooLarge) {
		err = fmt.Errorf("upload: %w", app.ErrResumeTooLarge)
	}
	var text string
	if err == nil {
		text, err = resumeText(r)
	}
	if err == nil {
		s.importResume(w, r, text)
		return
	}
	s.respond(w, r, noticeView{}, nil, err)
}

func resumeText(r *http.Request) (string, error) {
	defer r.MultipartForm.RemoveAll()
	file, _, err := r.FormFile("resume-file")
	if errors.Is(err, http.ErrMissingFile) {
		return r.PostFormValue("resume"), nil
	}
	if err != nil {
		return "", fmt.Errorf("resume file: %w", errBadForm)
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxResumeUpload))
	if err != nil {
		return "", fmt.Errorf("read resume file: %w", errBadForm)
	}
	if strings.TrimSpace(string(data)) == "" {
		return r.PostFormValue("resume"), nil
	}
	return string(data), nil
}

func (s *Server) importDemoResume(w http.ResponseWriter, r *http.Request) {
	if s.demoResume == "" {
		http.NotFound(w, r)
		return
	}
	s.importResume(w, r, s.demoResume)
}

func (s *Server) importResume(w http.ResponseWriter, r *http.Request, text string) {
	imported, err := s.app.ImportResume(r.Context(), text)
	if err == nil {
		s.record(imported.Outcome)
		s.holdImport(imported)
	}
	s.respond(w, r, noticeView{}, nil, err)
}
