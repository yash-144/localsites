package updates

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCheck(t *testing.T) {
	const macAsset = `"assets":[{"name":"LocalSites.dmg","state":"uploaded","size":100}]`
	const windowsAsset = `"assets":[{"name":"LocalSitesSetup.exe","state":"uploaded","size":100}]`
	tests := []struct {
		name, current, platform, fields, want, wantError string
		status                                           int
	}{
		{name: "new Mac beta", current: "0.1.0-beta.9", platform: "darwin", fields: `"tag_name":"v0.1.0-beta.10",` + macAsset, want: "0.1.0-beta.10"},
		{name: "stable Windows upgrade", current: "0.1.0-beta.4", platform: "windows", fields: `"tag_name":"v0.1.0",` + windowsAsset, want: "0.1.0"},
		{name: "current", current: "0.1.0-beta.4", platform: "darwin", fields: `"tag_name":"v0.1.0-beta.4"`},
		{name: "latest is older", current: "0.1.0", platform: "darwin", fields: `"tag_name":"v0.1.0-beta.4",` + macAsset},
		{name: "wrong platform", current: "0.1.0", platform: "windows", fields: `"tag_name":"v0.2.0",` + macAsset, wantError: "doesn’t have an installer"},
		{name: "incomplete upload", current: "0.1.0", platform: "darwin", fields: `"tag_name":"v0.2.0","assets":[{"name":"LocalSites.dmg","state":"starter","size":0}]`, wantError: "doesn’t have an installer"},
		{name: "invalid tag", current: "0.1.0", platform: "darwin", fields: `"tag_name":"v0.2/other",` + macAsset, wantError: "invalid release"},
		{name: "short tag", current: "0.1.0", platform: "darwin", fields: `"tag_name":"v1",` + macAsset, wantError: "invalid release"},
		{name: "draft", current: "0.1.0", platform: "darwin", fields: `"tag_name":"v0.2.0","draft":true,` + macAsset, wantError: "invalid release"},
		{name: "prerelease flag", current: "0.1.0", platform: "darwin", fields: `"tag_name":"v0.2.0-beta.1","prerelease":true,` + macAsset, wantError: "invalid release"},
		{name: "unavailable", current: "0.1.0", platform: "darwin", status: http.StatusServiceUnavailable, wantError: "Try again later"},
		{name: "development build", current: "", platform: "darwin", wantError: "unavailable for this build"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
				if request.Method != http.MethodGet || request.Header.Get("Accept") != "application/vnd.github+json" {
					t.Error("unexpected release request")
				}
				if tt.status != 0 {
					w.WriteHeader(tt.status)
				}
				fmt.Fprint(w, "{"+tt.fields+"}")
			}))
			defer server.Close()
			got, err := check(t.Context(), server.Client(), server.URL, tt.current, tt.platform)
			if tt.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantError) || got != "" {
					t.Fatalf("got %q, %v, want error containing %q", got, err, tt.wantError)
				}
			} else if err != nil || got != tt.want {
				t.Fatalf("got %q, %v, want %q", got, err, tt.want)
			}
		})
	}
}

func TestDownloadURL(t *testing.T) {
	for platform, filename := range map[string]string{"darwin": "LocalSites.dmg", "windows": "LocalSitesSetup.exe"} {
		got, err := DownloadURL("0.1.0-beta.4", "0.1.0-beta.5", platform)
		want := "https://github.com/yash-144/localsites-downloads/releases/download/v0.1.0-beta.5/" + filename
		if got != want || err != nil {
			t.Errorf("%s: got %q, %v, want %q", platform, got, err, want)
		}
	}
	for _, version := range []string{"0.1.0-beta.4", "0.0.9", "1.0.0/elsewhere", "https://example.org"} {
		if url, err := DownloadURL("0.1.0-beta.4", version, "darwin"); err == nil || url != "" {
			t.Errorf("accepted invalid update %q: %q", version, url)
		}
	}
}
