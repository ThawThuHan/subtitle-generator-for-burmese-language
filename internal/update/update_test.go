package update

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLatest(t *testing.T) {
	answer, status := "", http.StatusOK
	var got *http.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r
		w.WriteHeader(status)
		w.Write([]byte(answer))
	}))
	defer srv.Close()
	ctx := context.Background()

	// The page comes from the tag, not from html_url, so only this repository is opened.
	answer = `{"tag_name":"v0.6.0","html_url":"https://example.com/elsewhere","name":"ThawBurmeseSub 0.6.0"}`
	r, err := Latest(ctx, srv.Client(), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if want := (Release{Version: "0.6.0", Page: ReleasesPage + "/tag/v0.6.0"}); r != want {
		t.Errorf("got %+v, want %+v", r, want)
	}
	if got.Method != http.MethodGet || got.ContentLength > 0 || got.URL.RawQuery != "" {
		t.Errorf("request = %s %s (%d bytes); want a plain GET", got.Method, got.URL, got.ContentLength)
	}
	if got.Header.Get("User-Agent") == "" || got.Header.Get("Accept") != "application/vnd.github+json" {
		t.Errorf("headers = %v", got.Header)
	}

	for _, c := range []struct {
		name   string
		status int
		answer string
	}{
		{"no release yet", http.StatusNotFound, `{"message":"Not Found"}`},
		{"rate limited", http.StatusForbidden, `{"message":"API rate limit exceeded"}`},
		{"not JSON", http.StatusOK, `<html>`},
		{"no version in the tag", http.StatusOK, `{"tag_name":"latest"}`},
	} {
		status, answer = c.status, c.answer
		if r, err := Latest(ctx, srv.Client(), srv.URL); err == nil {
			t.Errorf("%s: got %+v, want an error", c.name, r)
		}
	}
}

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		latest, current string
		want            bool
	}{
		{"0.6.0", "0.5.0", true},
		{"0.5.1", "0.5.0", true},
		{"1.0.0", "0.9.9", true},
		{"0.10.0", "0.9.0", true}, // numbers, not text
		{"0.5.0", "0.5.0", false},
		{"0.4.9", "0.5.0", false},
		{"0.6.0", "dev", false},
		{"", "0.5.0", false},
		{"v0.6.0", "0.5.0", true},
	} {
		if got := Newer(c.latest, c.current); got != c.want {
			t.Errorf("Newer(%q, %q) = %v, want %v", c.latest, c.current, got, c.want)
		}
	}
}
