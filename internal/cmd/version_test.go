package cmd

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Masterminds/semver/v3"
	"github.com/rs/zerolog"
)

func TestVersionCheckSurvivesBadResponses(t *testing.T) {
	cases := map[string]struct {
		status int
		body   string
		want   string
	}{
		"rate limited": {http.StatusForbidden, `{"message":"API rate limit exceeded"}`, ""},
		"no tags":      {http.StatusOK, `[]`, ""},
		"latest tag":   {http.StatusOK, `[{"name":"v9.0.0"}]`, "v9.0.0"},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			cfg, _, _ := newModEnv(t)

			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.status)
				w.Write([]byte(tc.body))
			}))
			defer server.Close()

			url := tagsUrl
			tagsUrl = server.URL
			t.Cleanup(func() { tagsUrl = url })

			logger := zerolog.Nop()
			c := BuildVersion(&logger, cfg)
			c.SetContext(context.Background())

			if err := c.PreRunE(c, nil); err != nil {
				t.Fatal(err)
			}

			content, _ := os.ReadFile(filepath.Join(cfg.FS.GetCacheDir(), "version_info.json"))

			if tc.want == "" && len(content) != 0 {
				t.Errorf("cached a bad response: %q", content)
			}

			if !strings.Contains(string(content), tc.want) {
				t.Errorf("expected %q to be cached, got %q", tc.want, content)
			}
		})
	}
}

func TestVersionStatus(t *testing.T) {
	cases := map[[2]string]string{
		{"1.2.3", "1.2.3"}:           "updated!",
		{"1.2.3", "1.3.0"}:           "unstable!",
		{"2.0.0", "1.9.9"}:           "↓1 major",
		{"1.4.0", "1.2.0"}:           "↓2 minors",
		{"1.2.5", "1.2.3"}:           "↓2 patches",
		{"1.2.3-rc.2", "1.2.3-rc.1"}: "↓0 ?",
	}

	for in, want := range cases {
		got := versionStatus(semver.MustParse(in[0]), semver.MustParse(in[1]))
		if !strings.Contains(got, want) {
			t.Errorf("versionStatus(%s, %s) = %q, want %q", in[0], in[1], got, want)
		}
	}
}
