package webhook_producer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/evolution-foundation/evolution-go/pkg/config"
	logger_wrapper "github.com/evolution-foundation/evolution-go/pkg/logger"
)

// KRIONIX rc10: a failing webhook must log only scheme://host, never the path or query (they carry tokens).
func TestWebhookFailureLogsOnlyHost(t *testing.T) {
	cfg := &config.Config{LogDirectory: t.TempDir(), LogMaxSize: 1}
	manager := logger_wrapper.NewLoggerManager(cfg)
	p := &webhookProducer{loggerWrapper: manager}

	// nothing listens on port 1: the request fails with a *url.Error that embeds the full URL
	p.sendWebhookWithRetry("http://127.0.0.1:1/hooks/secret-path-token?apikey=SECRET123", []byte(`{}`), 1, 0, "inst-redact")
	_ = manager.GetLogger("inst-redact").Close()

	logged, err := os.ReadFile(filepath.Join(cfg.LogDirectory, "inst-redact", "instance.log"))
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"secret-path-token", "SECRET123", "apikey"} {
		if strings.Contains(string(logged), secret) {
			t.Fatalf("webhook log leaks %q:\n%s", secret, logged)
		}
	}
	if !strings.Contains(string(logged), "http://127.0.0.1:1") {
		t.Fatalf("webhook log must keep the host:\n%s", logged)
	}
}
