package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestEndpoint(t *testing.T) {
	for _, tt := range []struct {
		method, path, body string
		status             int
		want               string
	}{
		{"HEAD", "/new-api-for-dify", "", 404, "404 page not found"},
		{"POST", "/missing", "", 404, "404 page not found"},
		{"POST", "/new-api-for-dify", "{", 400, `{"error":"unexpected EOF"}`},
		{"POST", "/new-api-for-dify", `{"point":"ping"}`, 200, `{"result":"pong"}`},
		{"POST", "/new-api-for-dify", "{}", 400, `{"error":"invalid point"}`},
		{"POST", "/new-api-for-dify", `{"point":"app.external_data_tool.query"}`, 400, `{"error":"missing keyword"}`},
	} {
		w := httptest.NewRecorder()
		serveDify(w, httptest.NewRequest(tt.method, tt.path, strings.NewReader(tt.body)))
		if w.Code != tt.status || w.Body.String() != tt.want {
			t.Errorf("%s %s %s: %d %q", tt.method, tt.path, tt.body, w.Code, w.Body.String())
		}
	}
	w := httptest.NewRecorder()
	serveDify(w, httptest.NewRequest("POST", "/new-api-for-dify/?q=x", nil))
	if w.Code != 307 || w.Header().Get("Location") != "/new-api-for-dify?q=x" {
		t.Fatalf("redirect %d %v", w.Code, w.Header())
	}
}

type upstreamFunc func(*http.Request) (*http.Response, error)

func (f upstreamFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestQuery(t *testing.T) {
	old := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = old })
	http.DefaultTransport = upstreamFunc(func(r *http.Request) (*http.Response, error) {

		data, _ := io.ReadAll(r.Body)
		if r.Method != "POST" || r.URL.Path != "/multi-search" || r.Header.Get("Authorization") != "Bearer soulteary" || string(data) != `{"queries":[{"indexUid":"movies","q":"demo","limit":3,"offset":0}]}` {
			t.Fatalf("request %s %s %s", r.Method, r.URL, data)
		}
		body := `{"results":[{"hits":[{"title":"A","overview":"B"}]}]}`

		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	w := httptest.NewRecorder()
	serveDify(w, httptest.NewRequest("POST", "/new-api-for-dify", strings.NewReader(`{"point":"app.external_data_tool.query","params":{"inputs":{"keywords":" demo "}}}`)))
	if w.Code != 200 || w.Header().Get("Content-Type") != "application/json; charset=utf-8" || w.Body.String() != `{"result":"- 标题：A\n- 简介：B\n\n"}` {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
}
