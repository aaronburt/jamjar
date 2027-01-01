package server

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func (h *harness) upload(cookie *http.Cookie, name, content string) fileBody {
	h.t.Helper()
	response := h.do(http.MethodPost, "/api/uploads?name="+url.QueryEscape(name), content, cookie)
	require.Equal(h.t, http.StatusCreated, response.Code, response.Body.String())
	return decode[struct {
		File fileBody `json:"file"`
	}](h.t, response).File
}

func TestAMessageCanBeOnlyFiles(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.signedInWithAModel()
	first, second := h.upload(cookie, "folder/a report.pdf", "hello"), h.upload(cookie, "two.txt", "")
	assert.Equal(t, fileBody{ID: first.ID, Name: "a report.pdf", Size: 5}, first)

	response := h.do(http.MethodPost, "/api/jobs", fmt.Sprintf(`{"message":" ","files":[%q,%q]}`, first.ID, second.ID), cookie)
	require.Equal(t, http.StatusCreated, response.Code, response.Body.String())
	job := decode[jobResponse](t, response).Job
	assert.Equal(t, "a report.pdf", job.Title)
	assert.True(t, job.SafetyCheck)

	shown := decode[jobResponse](t, h.do(http.MethodGet, "/api/jobs/"+job.ID, "", cookie))
	assert.Equal(t, "a report.pdf", shown.Job.Title)
	assert.Empty(t, shown.Messages[0].Text)
	assert.Equal(t, []fileBody{first, second}, shown.Messages[0].Files)

	third := h.upload(cookie, "three.txt", "3")
	added := h.do(http.MethodPost, "/api/jobs/"+job.ID+"/messages", fmt.Sprintf(`{"message":"And this","files":[%q]}`, third.ID), cookie)
	require.Equal(t, http.StatusCreated, added.Code, added.Body.String())
	assert.Equal(t, []fileBody{third}, decode[jobResponse](t, added).Message.Files)

	again := h.do(http.MethodPost, "/api/jobs/"+job.ID+"/messages", fmt.Sprintf(`{"message":"Again","files":[%q]}`, third.ID), cookie)
	assert.Equal(t, http.StatusConflict, again.Code)
	assert.Contains(t, again.Body.String(), "file_not_found")
}

func TestUploadsAreLimitedAndCanBeTakenBack(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.signedInWithAModel()
	assert.Equal(t, http.StatusUnauthorized, h.do(http.MethodPost, "/api/uploads?name=a", "x", nil).Code)
	assert.Equal(t, http.StatusBadRequest, h.do(http.MethodPost, "/api/uploads?name=..", "x", cookie).Code)
	large := h.do(http.MethodPost, "/api/uploads?name=a", strings.Repeat("x", 100_000_001), cookie)
	assert.Equal(t, http.StatusRequestEntityTooLarge, large.Code)
	assert.Contains(t, large.Body.String(), "file_too_large")

	file := h.upload(cookie, "one.txt", "1")
	assert.Equal(t, http.StatusNoContent, h.do(http.MethodDelete, "/api/uploads/"+file.ID, "", cookie).Code)
	assert.Equal(t, http.StatusNotFound, h.do(http.MethodDelete, "/api/uploads/"+file.ID, "", cookie).Code)

	many := `"x"` + strings.Repeat(`,"x"`, 20)
	refused := h.do(http.MethodPost, "/api/jobs", `{"message":"hi","files":[`+many+`]}`, cookie)
	assert.Equal(t, http.StatusBadRequest, refused.Code)
	assert.Contains(t, refused.Body.String(), "at most 20 files")
}

func TestAChatsModelAndSafetyCheckCanBeSetAtTheStartAndChangedLater(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.signedInWithAModel()
	usual := decode[jobResponse](t, h.do(http.MethodPost, "/api/jobs", withMessage("one"), cookie)).Job

	started := decode[jobResponse](t, h.do(http.MethodPost, "/api/jobs", `{"message":"two","model":"openai/another","safety_check":false}`, cookie)).Job
	assert.Equal(t, "openai/another", started.Model)
	assert.False(t, started.SafetyCheck)

	changed := h.do(http.MethodPut, "/api/jobs/"+started.ID, `{"safety_check":true}`, cookie)
	require.Equal(t, http.StatusOK, changed.Code, changed.Body.String())
	started.SafetyCheck = true
	assert.Equal(t, started, decode[jobResponse](t, changed).Job)
	started.Model = usual.Model
	assert.Equal(t, started, decode[jobResponse](t, h.do(http.MethodPut, "/api/jobs/"+started.ID, `{"model":"`+usual.Model+`"}`, cookie)).Job)

	for body, status := range map[string]int{`{}`: http.StatusBadRequest, `{"model":"nameless"}`: http.StatusBadRequest, `{"model":"groq/other"}`: http.StatusBadRequest} {
		assert.Equal(t, status, h.do(http.MethodPut, "/api/jobs/"+started.ID, body, cookie).Code, body)
	}
	assert.Equal(t, http.StatusNotFound, h.do(http.MethodPut, "/api/jobs/nothing", `{"safety_check":true}`, cookie).Code)
}

func TestAChatStartsWithEverythingOnAndEachSwitchChangesAlone(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.signedInWithAModel()
	job := decode[jobResponse](t, h.do(http.MethodPost, "/api/jobs", withMessage("one"), cookie)).Job
	assert.True(t, job.Web && job.Commands && job.SafetyCheck)

	limited := decode[jobResponse](t, h.do(http.MethodPost, "/api/jobs", `{"message":"two","web":false,"commands":false}`, cookie)).Job
	assert.False(t, limited.Web || limited.Commands)
	assert.True(t, limited.SafetyCheck)

	job.Commands = false
	assert.Equal(t, job, decode[jobResponse](t, h.do(http.MethodPut, "/api/jobs/"+job.ID, `{"commands":false}`, cookie)).Job)
	job.Web = false
	assert.Equal(t, job, decode[jobResponse](t, h.do(http.MethodPut, "/api/jobs/"+job.ID, `{"web":false}`, cookie)).Job)
}

func TestAChatWithoutCommandsTakesNoFiles(t *testing.T) {
	h := newHarness(t, "http://localhost:8080")
	cookie := h.signedInWithAModel()
	job := decode[jobResponse](t, h.do(http.MethodPost, "/api/jobs", `{"message":"one","commands":false}`, cookie)).Job

	requireError(t, h.do(http.MethodPost, "/api/jobs", `{"message":"two","files":["a"],"commands":false}`, cookie), http.StatusConflict, "commands_off")
	requireError(t, h.do(http.MethodPost, "/api/jobs/"+job.ID+"/messages", `{"message":"two","files":["a"]}`, cookie), http.StatusConflict, "commands_off")
}
