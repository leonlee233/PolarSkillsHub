package psh

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	releasesAPI = "https://api.github.com/repos/leonlee233/PolarSkillsHub/releases?per_page=30"
	releasesURL = "https://github.com/leonlee233/PolarSkillsHub/releases"
)

// Match the PSH release workflow, not arbitrary Git refs or full SemVer.
var versionPattern = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(?:-(alpha|beta|rc)\.([1-9][0-9]*))?$`)

func releaseOrder(tag string) ([5]int, bool) {
	var key [5]int
	m := versionPattern.FindStringSubmatch(tag)
	if m == nil {
		return key, false
	}
	// A final release follows every prerelease of the same core version.
	key[3] = slices.Index([]string{"alpha", "beta", "rc", ""}, m[4])
	for _, i := range []int{0, 1, 2, 4} {
		if m[i+1] != "" {
			n, err := strconv.Atoi(m[i+1])
			if err != nil {
				return key, false
			}
			key[i] = n
		}
	}
	return key, key[0] <= 255 && key[1] <= 255 && key[2] <= 64 && key[4] <= 249
}

// Update is an explicit, anonymous release check. It never installs code or
// opens a skill library. Use only the project's own download page, not API URLs.
func Update() error {
	return checkUpdate(Version, http.DefaultTransport, os.Stdout)
}

func checkUpdate(version string, transport http.RoundTripper, out io.Writer) error {
	base := strings.TrimSuffix(strings.TrimPrefix(version, "v"), "-dev")
	current, ok := releaseOrder("v" + base)
	if !ok {
		return fmt.Errorf("unknown build version; compare manually at %s", releasesURL)
	}
	dev := strings.HasSuffix(version, "-dev")
	stable := !dev && !strings.Contains(base, "-")
	client := http.Client{
		Transport: transport, Timeout: 10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	resp, err := client.Get(releasesAPI)
	if err != nil {
		return fmt.Errorf("cannot reach GitHub; check your connection or visit %s", releasesURL)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusForbidden, http.StatusTooManyRequests:
		return fmt.Errorf("GitHub denied or rate-limited the release check; retry later or visit %s", releasesURL)
	default:
		return fmt.Errorf("GitHub release check returned HTTP %d; see %s", resp.StatusCode, releasesURL)
	}
	var releases []struct {
		Tag        string `json:"tag_name"`
		Draft      bool   `json:"draft"`
		Prerelease bool   `json:"prerelease"`
	}
	const limit = 4 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || len(data) > limit || json.Unmarshal(data, &releases) != nil || releases == nil {
		return fmt.Errorf("invalid GitHub release list; see %s", releasesURL)
	}
	var best [5]int
	var tag string
	for _, r := range releases {
		if r.Draft || stable && (r.Prerelease || strings.Contains(r.Tag, "-")) {
			continue
		}
		if k, ok := releaseOrder(r.Tag); ok && (tag == "" || slices.Compare(k[:], best[:]) > 0) {
			best, tag = k, r.Tag
		}
	}
	fmt.Fprintln(out, "Installed: psh", version)
	switch cmp := slices.Compare(best[:], current[:]); {
	case tag == "":
		fmt.Fprintln(out, "No matching published version among recent releases. See", releasesURL)
	case cmp < 0 || cmp == 0 && !dev:
		fmt.Fprintln(out, "No newer version among recent releases. See", releasesURL)
	default:
		fmt.Fprintf(out, "Update available: %s\n%s/tag/%s\n", tag, releasesURL, tag)
		fmt.Fprintln(out, "Verify the package against SHA256SUMS and its GitHub attestation before installing.")
		fmt.Fprintln(out, "If using the macOS service, stop it with the old binary and restart it with the new one. Check PolarMemory's pshCommand path.")
	}
	return nil
}
