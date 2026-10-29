package server

import (
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"

	"hunsu/internal/chat"
	"hunsu/internal/export"
	"hunsu/internal/history"
	"hunsu/internal/project"
	"hunsu/internal/render"
)

var errBadID = errors.New("the id must be a number")

// code 는 화면이 오류를 사용자의 언어로 보여 줄 때 쓴다.
var errorStatus = []struct {
	err    error
	status int
	code   string
}{
	{project.ErrNotEditable, http.StatusForbidden, "not-editable"},
	{project.ErrChanged, http.StatusPreconditionFailed, "changed"},
	{project.ErrNotAsset, http.StatusUnsupportedMediaType, "not-asset"},
	{project.ErrTooLarge, http.StatusRequestEntityTooLarge, "too-large"},
	{project.ErrNotPage, http.StatusNotFound, "not-page"},
	{render.ErrWidth, http.StatusBadRequest, "width"},
	{export.ErrNoRenderer, http.StatusNotImplemented, "no-chrome"},
	{errBadID, http.StatusBadRequest, "bad-id"},
	{fs.ErrNotExist, http.StatusNotFound, "not-found"},
	{fs.ErrExist, http.StatusConflict, "exists"},
	{chat.ErrEmptyPrompt, http.StatusBadRequest, "empty-prompt"},
	{chat.ErrBusy, http.StatusConflict, "busy"},
	{history.ErrNothingToUndo, http.StatusConflict, "nothing-to-undo"},
	{history.ErrNoVersion, http.StatusNotFound, "no-version"},
	{history.ErrNoVariant, http.StatusNotFound, "no-variant"},
	{chat.ErrVariantCount, http.StatusBadRequest, "variant-count"},
	{chat.ErrNoVariants, http.StatusConflict, "no-variants"},
}

func writeError(w http.ResponseWriter, err error) {
	status, code := http.StatusInternalServerError, "internal"
	for _, e := range errorStatus {
		if errors.Is(err, e.err) {
			status, code = e.status, e.code
			break
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]string{"code": code, "message": err.Error()})
}
