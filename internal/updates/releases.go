package updates

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"golang.org/x/mod/semver"
)

const (
	Website   = "https://localsites.yashgoel.tech"
	repo      = "yash-144/localsites-downloads"
	releases  = "https://github.com/" + repo + "/releases"
	latestAPI = "https://api.github.com/repos/" + repo + "/releases/latest"
)

var releaseClient = &http.Client{
	Timeout: 8 * time.Second,
	CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

func installer(platform string) string {
	switch platform {
	case "darwin":
		return "LocalSites.dmg"
	case "windows":
		return "LocalSitesSetup.exe"
	default:
		return ""
	}
}

func validTag(tag string) bool {
	return semver.IsValid(tag) && tag == semver.Canonical(tag)+semver.Build(tag)
}

// Check returns a newer version when the latest release has a usable installer.
func Check(ctx context.Context, current, platform string) (string, error) {
	return check(ctx, releaseClient, latestAPI, current, platform)
}

func check(ctx context.Context, client *http.Client, endpoint, current, platform string) (string, error) {
	assetName := installer(platform)
	if !validTag("v"+current) || assetName == "" {
		return "", errors.New("Update checks are unavailable for this build.")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", err
	}
	request.Header.Set("Accept", "application/vnd.github+json")
	request.Header.Set("User-Agent", "Local Sites")
	response, err := client.Do(request)
	if err != nil {
		return "", errors.New("Couldn’t reach GitHub. Check your connection and try again.")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "", errors.New("GitHub couldn’t check for updates. Try again later.")
	}

	var release struct {
		Tag        string `json:"tag_name"`
		Draft      bool   `json:"draft"`
		Prerelease bool   `json:"prerelease"`
		Assets     []struct {
			Name  string `json:"name"`
			State string `json:"state"`
			Size  int64  `json:"size"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&release); err != nil ||
		!validTag(release.Tag) || release.Draft || release.Prerelease {
		return "", errors.New("GitHub returned an invalid release. Try again later.")
	}
	if semver.Compare(release.Tag, "v"+current) <= 0 {
		return "", nil
	}
	for _, asset := range release.Assets {
		if asset.Name == assetName && asset.State == "uploaded" && asset.Size > 0 {
			return release.Tag[1:], nil
		}
	}
	return "", errors.New("The latest release doesn’t have an installer for this platform yet.")
}

// DownloadURL constructs a URL from the known repository and installer name.
func DownloadURL(current, next, platform string) (string, error) {
	assetName := installer(platform)
	tag := "v" + next
	if assetName == "" || !validTag("v"+current) || !validTag(tag) || semver.Compare(tag, "v"+current) <= 0 {
		return "", errors.New("This update isn’t available for your version of Local Sites.")
	}
	return releases + "/download/" + tag + "/" + assetName, nil
}

func ReleaseNotesURL(version string) string {
	if tag := "v" + version; validTag(tag) {
		return releases + "/tag/" + tag
	}
	return releases
}
