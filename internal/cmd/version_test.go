package cmd

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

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

			if err := c.PreRunE(c.Command, nil); err != nil {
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
