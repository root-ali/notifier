package sender

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/spf13/viper"
)

func TestSMSProviderDefault(t *testing.T) {
	viper.Reset()
	t.Setenv("SMS_PROVIDER", "")
	if got := smsProvider(); got != "kavenegar" {
		t.Errorf("provider = %q, want kavenegar", got)
	}
}

func TestSMSSenderFarazSMS(t *testing.T) {
	called := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		body, _ := io.ReadAll(r.Body)
		var payload farazSMSSimpleRequest
		_ = json.Unmarshal(body, &payload)
		if payload.Text != "hello" {
			t.Errorf("text = %q, want hello", payload.Text)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"success","message":"","data":{"id":1,"type":"simple","status":"in-queue"}}`))
	}))
	defer server.Close()

	viper.Reset()
	t.Setenv("SMS_PROVIDER", "farazsms")
	t.Setenv("FARAZSMS_API_KEY", "test-api-key")
	t.Setenv("FARAZSMS_LINE_NUMBER", "90008361")
	t.Setenv("FARAZSMS_BASE_URL", server.URL)

	if err := SMSSender("09120000000", "hello"); err != nil {
		t.Fatalf("SMSSender returned error: %v", err)
	}
	if !called {
		t.Fatal("expected Faraz SMS endpoint to be called")
	}
}

func TestSMSSenderUnsupportedProvider(t *testing.T) {
	viper.Reset()
	t.Setenv("SMS_PROVIDER", "unknown")

	err := SMSSender("09120000000", "hello")
	if err == nil {
		t.Fatal("expected error for unsupported provider")
	}
}
