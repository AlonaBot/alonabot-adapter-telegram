package instance

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/AlonaBot/alonabot-adapter-telegram/internal/client"
)

// TestMediaDownloadRedaction 验证下载各失败阶段的凭据脱敏及重定向隔离。
func TestMediaDownloadRedaction(t *testing.T) {
	const token = "local-secret-token"
	for _, stage := range []string{"getFile", "download", "redirect", "transport"} {
		t.Run(stage, func(t *testing.T) {
			var leaked atomic.Bool
			external := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { leaked.Store(true) }))
			defer external.Close()
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if strings.HasSuffix(r.URL.Path, "/getFile") {
					if stage == "getFile" {
						_, err := io.WriteString(w, `{"ok":false,"error_code":400,"description":"bad `+token+`"}`)
						if err != nil {
							t.Error(err)
						}
						return
					}
					_, err := io.WriteString(w, `{"ok":true,"result":{"file_path":"test-file"}}`)
					if err != nil {
						t.Error(err)
					}
					return
				}
				switch stage {
				case "redirect":
					http.Redirect(w, r, external.URL+"/"+token, http.StatusFound)
				case "transport":
					connection, _, err := w.(http.Hijacker).Hijack()
					if err != nil {
						t.Error(err)
						return
					}
					if err := connection.Close(); err != nil {
						t.Error(err)
					}
				default:
					http.Error(w, "failed "+token, http.StatusBadGateway)
				}
			}))
			defer server.Close()
			client, err := client.New(client.Config{Token: token, APIMode: client.SelfHosted, APIBaseURL: server.URL})
			if err != nil {
				t.Fatal(err)
			}
			defer client.HTTP.CloseIdleConnections()
			inst := &instance{client: client}
			_, _, _, err = inst.ReadPlatformFile(context.Background(), "file-id", 0, 10)
			if err == nil || strings.Contains(err.Error(), token) {
				t.Fatalf("unsafe error: %v", err)
			}
			if leaked.Load() {
				t.Fatal("download followed redirect")
			}
		})
	}
}
