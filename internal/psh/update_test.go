package psh

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

// Intercept all requests, including any unexpected redirect or asset download.
type releaseTransport func(*http.Request) (*http.Response, error)

func (f releaseTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestUpdate(t *testing.T) {
	const list = `[
		{"tag_name":"v9.0.0", "draft":true},
		{"tag_name":"v8.0.0/evil"},
		{"tag_name":"v256.0.0"},
		{"tag_name":"v3.0.0-alpha.0"},
		{"tag_name":"v3.0.0-rc.250"},
		{"tag_name":"v1.10.0", "html_url":"https://untrusted.invalid"},
		{"tag_name":"v2.0.0-alpha.10", "prerelease":true},
		{"tag_name":"v2.0.0-alpha.2"},
		{"tag_name":"v1.9.0"}
	]`
	for _, tc := range []struct {
		version, body, want string
	}{
		{"1.9.0", list, "Update available: v1.10.0"},
		{"v1.10.0", list, "No newer"},
		{"v2.0.0-alpha.2", list, "Update available: v2.0.0-alpha.10"},
		{"2.0.0-alpha.2-dev", list, "Update available: v2.0.0-alpha.10"},
		{"2.0.0-alpha.10-dev", list, "Update available: v2.0.0-alpha.10"},
		{"2.0.0-alpha.10", list, "No newer"},
		{"2.0.0-beta.1", list, "No newer"},
		{"v1.10.0-rc.2", `[{"tag_name":"v1.10.0"}]`, "Update available: v1.10.0"},
		{"1.0.0", `[{"tag_name":"v2.0.0","prerelease":true}]`, "No matching"},
		{"1.0.0", `[]`, "No matching"},
	} {
		var out strings.Builder
		err := checkUpdate(tc.version, releaseTransport(func(r *http.Request) (*http.Response, error) {
			if r.Method != "GET" || r.URL.String() != releasesAPI || r.Body != nil || r.Header.Get("Authorization") != "" {
				t.Fatalf("unexpected release request: %v", r)
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
		}), &out)
		got := out.String()
		if err != nil || !strings.Contains(got, tc.want) || strings.Contains(got, "untrusted") {
			t.Fatalf("%s: wanted %q, got %q (%v)", tc.version, tc.want, got, err)
		}
		if tag, ok := strings.CutPrefix(tc.want, "Update available: "); ok {
			for _, text := range []string{releasesURL + "/tag/" + tag, "SHA256SUMS", "attestation", "pshCommand"} {
				if !strings.Contains(got, text) {
					t.Errorf("%s: missing %q", tc.version, text)
				}
			}
		}
	}
}

func TestUpdateErrors(t *testing.T) {
	for status, want := range map[int]string{0: "cannot reach", 200: "invalid", 302: "HTTP 302", 403: "rate-limited", 429: "rate-limited", 503: "HTTP 503"} {
		err := checkUpdate("v1.0.0", releaseTransport(func(r *http.Request) (*http.Response, error) {
			if r.URL.String() != releasesAPI {
				t.Fatal("followed redirect")
			}
			if status == 0 {
				return nil, errors.New("untrusted")
			}
			return &http.Response{StatusCode: status, Header: http.Header{"Location": {"https://untrusted.invalid"}}, Body: io.NopCloser(strings.NewReader("untrusted"))}, nil
		}), io.Discard)
		if err == nil || !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), "untrusted") {
			t.Errorf("HTTP %d: %v", status, err)
		}
	}
}
