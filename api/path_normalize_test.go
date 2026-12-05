package api

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const stubChatCompletion = `{"id":"chatcmpl-test","object":"chat.completion","created":1,"model":"moonshotai/kimi-k3.1-pro","choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`

func TestCanonicalAPIPath(t *testing.T) {
	cases := []struct{ in, want string }{
		{"", "/"},
		{"/", "/"},
		{"/v1/chat/completions", "/v1/chat/completions"},
		{"/chat/completions", "/v1/chat/completions"},
		{"/v1/v1/chat/completions", "/v1/chat/completions"},
		{"/v1/chat/completions/", "/v1/chat/completions"},
		{"/v1/chat/completions/chat/completions", "/v1/chat/completions"},
		{"/v1/chat/completions/v1/chat/completions", "/v1/chat/completions"},
		{"/v1//chat//completions", "/v1/chat/completions"},
		{"/v1/messages", "/v1/messages"},
		{"/messages", "/v1/messages"},
		{"/v1/v1/messages", "/v1/messages"},
		{"/v1/messages/count_tokens", "/v1/messages/count_tokens"},
		{"/v1/v1/messages/count_tokens", "/v1/messages/count_tokens"},
		{"/v1/responses", "/v1/responses"},
		{"/v1/v1/responses", "/v1/responses"},
		{"/v1/models", "/v1/models"},
		{"/v1/v1/models", "/v1/models"},
		{"/v1/models/", "/v1/models"},
		{"/v1/models/moonshotai/kimi-k3.1-pro", "/v1/models/moonshotai/kimi-k3.1-pro"},
		{"/v1/v1/models/moonshotai/kimi-k3.1-pro", "/v1/models/moonshotai/kimi-k3.1-pro"},
		{"/health/", "/health"},
		{"/admin/", "/admin"},
		{"/foo", "/foo"},
	}
	for _, c := range cases {
		if got := canonicalAPIPath(c.in); got != c.want {
			t.Errorf("canonicalAPIPath(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// chatStub records the upstream path and returns a minimal Chat Completions
// response so the translated handlers can complete.
func chatStub(gotPath *string) func() {
	return withStubUpstream(roundTripFunc(func(r *http.Request) (*http.Response, error) {
		*gotPath = r.URL.Path
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": {"application/json"}},
			Body:       io.NopCloser(strings.NewReader(stubChatCompletion)),
		}, nil
	}))
}

func TestHandlerForwardsNormalizedChatPath(t *testing.T) {
	paths := []string{
		"/v1/chat/completions",
		"/v1/v1/chat/completions",
		"/chat/completions",
		"/v1/chat/completions/",
		"/v1/chat/completions/chat/completions",
		"/v1/chat/completions/v1/chat/completions",
	}
	body := `{"model":"moonshotai/kimi-k3.1-pro","messages":[{"role":"user","content":"hi"}],"max_tokens":16}`
	for _, path := range paths {
		var gotPath string
		restore := chatStub(&gotPath)
		r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		rec := httptest.NewRecorder()
		Handler(rec, r)
		restore()

		if rec.Code != http.StatusOK {
			t.Errorf("%s: status = %d, want 200", path, rec.Code)
		}
		if gotPath != "/v1/chat/completions" {
			t.Errorf("%s: upstream path = %q, want /v1/chat/completions", path, gotPath)
		}
	}
}

func TestHandlerNormalizesMessagesPath(t *testing.T) {
	var gotPath string
	restore := chatStub(&gotPath)
	defer restore()

	body := `{"model":"moonshotai/kimi-k3.1-pro","max_tokens":16,"messages":[{"role":"user","content":"hi"}]}`
	r := httptest.NewRequest(http.MethodPost, "/v1/v1/messages", strings.NewReader(body))
	rec := httptest.NewRecorder()
	Handler(rec, r)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", rec.Code)
	}
	if gotPath != "/v1/chat/completions" {
		t.Errorf("upstream path = %q, want /v1/chat/completions", gotPath)
	}
	if !strings.Contains(rec.Body.String(), `"type":"message"`) {
		t.Errorf("response is not an Anthropic message: %s", rec.Body.String())
	}
}

func TestHandlerNormalizesResponsesPath(t *testing.T) {
	var gotPath string
	restore := chatStub(&gotPath)
	defer restore()

	body := `{"model":"moonshotai/kimi-k3.1-pro","input":"hi","max_output_tokens":16}`
	r := httptest.NewRequest(http.MethodPost, "/v1/v1/responses", strings.NewReader(body))
	rec := httptest.NewRecorder()
	Handler(rec, r)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", rec.Code)
	}
	if gotPath != "/v1/chat/completions" {
		t.Errorf("upstream path = %q, want /v1/chat/completions", gotPath)
	}
	if !strings.Contains(rec.Body.String(), `"object":"response"`) {
		t.Errorf("response is not a Responses object: %s", rec.Body.String())
	}
}

func TestHandlerLeavesUnknownPathsAlone(t *testing.T) {
	var gotPath string
	restore := withStubUpstream(roundTripFunc(func(r *http.Request) (*http.Response, error) {
		gotPath = r.URL.Path
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": {"text/plain"}},
			Body:       io.NopCloser(strings.NewReader("ok")),
		}, nil
	}))
	defer restore()

	r := httptest.NewRequest(http.MethodGet, "/foo", nil)
	rec := httptest.NewRecorder()
	Handler(rec, r)

	if gotPath != "/foo" {
		t.Errorf("upstream path = %q, want /foo", gotPath)
	}
}
