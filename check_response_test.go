package trivec_test

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"

	httperr "github.com/omniboost/go-httperr"
	trivec "github.com/omniboost/go-trivec"
)

func TestCheckResponse(t *testing.T) {
	tests := []struct {
		name        string
		status      int
		contentType string
		body        string
		wantNil     bool
		wantMsg     []string
	}{
		{name: "ok", status: 200, contentType: "application/json", body: `{}`, wantNil: true},
		{name: "plain text from proxy", status: 502, contentType: "text/plain", body: "Tunnel not reachable\n", wantMsg: []string{"502 Bad Gateway", "Tunnel not reachable"}},
		{name: "html page", status: 503, contentType: "text/html", body: "<html><body>Service Unavailable</body></html>", wantMsg: []string{"503 Service Unavailable", "text/html"}},
		{name: "empty body", status: 500, contentType: "text/plain", body: "", wantMsg: []string{"500 Internal Server Error", "empty"}},
		{name: "validation errors", status: 400, contentType: "application/json", body: `{"errors":{"date":["date is invalid"]},"title":"One or more validation errors occurred."}`, wantMsg: []string{"400 Bad Request", "date is invalid"}},
		{name: "web api http error", status: 404, contentType: "application/json; charset=utf-8", body: `{"$type":"System.Web.Http.HttpError","Message":"No HTTP resource","MessageDetail":"No action"}`, wantMsg: []string{"404 Not Found", "No HTTP resource"}},
		{name: "json title only", status: 401, contentType: "application/json", body: `{"title":"Unauthorized"}`, wantMsg: []string{"401 Unauthorized", "Unauthorized"}},
		{name: "unknown json", status: 500, contentType: "application/json", body: `{"foo":"bar"}`, wantMsg: []string{"500 Internal Server Error", `"foo"`}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := &http.Response{
				StatusCode: tt.status,
				Status:     strconv.Itoa(tt.status) + " " + http.StatusText(tt.status),
				Header:     http.Header{"Content-Type": []string{tt.contentType}},
				Body:       io.NopCloser(bytes.NewBufferString(tt.body)),
			}

			err := trivec.CheckResponse(r)
			if tt.wantNil {
				if err != nil {
					t.Fatalf("expected nil, got %v", err)
				}
				return
			}
			if err == nil {
				t.Fatal("expected error, got nil")
			}

			var he *httperr.Error
			if !errors.As(err, &he) || he.StatusCode != tt.status {
				t.Fatalf("expected *httperr.Error with status %d, got %T %v", tt.status, err, err)
			}
			for _, m := range tt.wantMsg {
				if !strings.Contains(err.Error(), m) {
					t.Errorf("error %q does not contain %q", err.Error(), m)
				}
			}

			// body must still be readable afterwards
			b, _ := io.ReadAll(r.Body)
			if string(b) != tt.body {
				t.Errorf("body not restored: %q", b)
			}
		})
	}
}
