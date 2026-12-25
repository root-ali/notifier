package sender

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/spf13/viper"
)

func setupFarazSMSEnv(t *testing.T, baseURL string) {
	t.Helper()
	viper.Reset()
	t.Setenv("FARAZSMS_API_KEY", "test-api-key")
	t.Setenv("FARAZSMS_LINE_NUMBER", "90008361")
	t.Setenv("FARAZSMS_BASE_URL", baseURL)
}

func TestFarazSMSSenderSuccess(t *testing.T) {
	var gotMethod, gotPath, gotAPIKey, gotContentType, gotAccept string
	var gotAuth string
	var gotBody farazSMSSimpleRequest

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotAPIKey = r.Header.Get("Api-Key")
		gotContentType = r.Header.Get("Content-Type")
		gotAccept = r.Header.Get("Accept")
		gotAuth = r.Header.Get("Authorization")

		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read body: %v", err)
		}
		if err := json.Unmarshal(body, &gotBody); err != nil {
			t.Errorf("decode body: %v", err)
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"success","message":"","data":{"id":6976329,"type":"simple","status":"in-queue","metadata":{},"schedule":null}}`))
	}))
	defer server.Close()

	setupFarazSMSEnv(t, server.URL)

	if err := FarazSMSSender("09120000000,09120000002", "alert firing"); err != nil {
		t.Fatalf("FarazSMSSender returned error: %v", err)
	}

	if gotMethod != http.MethodPost {
		t.Errorf("method = %q, want POST", gotMethod)
	}
	if gotPath != "/ws/v1/sms/simple" {
		t.Errorf("path = %q, want /ws/v1/sms/simple", gotPath)
	}
	if gotAPIKey != "test-api-key" {
		t.Errorf("Api-Key = %q, want test-api-key", gotAPIKey)
	}
	if gotContentType != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", gotContentType)
	}
	if gotAccept != "application/json" {
		t.Errorf("Accept = %q, want application/json", gotAccept)
	}
	if gotAuth != "" {
		t.Errorf("Authorization header should be empty, got %q", gotAuth)
	}
	if gotBody.Text != "alert firing" {
		t.Errorf("text = %q, want alert firing", gotBody.Text)
	}
	if gotBody.LineNumber != "90008361" {
		t.Errorf("line_number = %q, want 90008361", gotBody.LineNumber)
	}
	if gotBody.NumberFormat != "english" {
		t.Errorf("number_format = %q, want english", gotBody.NumberFormat)
	}
	if len(gotBody.Recipients) != 2 || gotBody.Recipients[0] != "09120000000" || gotBody.Recipients[1] != "09120000002" {
		t.Errorf("recipients = %#v, want [09120000000 09120000002]", gotBody.Recipients)
	}
}

func TestFarazSMSSenderUnauthorized(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"status":"error","message":"Api-Key not valid","data":null}`))
	}))
	defer server.Close()

	setupFarazSMSEnv(t, server.URL)

	err := FarazSMSSender("09120000000", "alert firing")
	if err == nil {
		t.Fatal("expected error for unauthorized response")
	}
	apiErr, ok := err.(*FarazSMSAPIError)
	if !ok {
		t.Fatalf("error type = %T, want *FarazSMSAPIError", err)
	}
	if apiErr.Message != "Api-Key not valid" {
		t.Errorf("message = %q, want Api-Key not valid", apiErr.Message)
	}
}

func TestFarazSMSSenderAPIErrorStatus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"error","message":"insufficient balance","data":null}`))
	}))
	defer server.Close()

	setupFarazSMSEnv(t, server.URL)

	err := FarazSMSSender("09120000000", "alert firing")
	if err == nil {
		t.Fatal("expected error for api error status")
	}
	apiErr, ok := err.(*FarazSMSAPIError)
	if !ok {
		t.Fatalf("error type = %T, want *FarazSMSAPIError", err)
	}
	if apiErr.Message != "insufficient balance" {
		t.Errorf("message = %q, want insufficient balance", apiErr.Message)
	}
}

func TestFarazSMSSenderHTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte("upstream unavailable"))
	}))
	defer server.Close()

	setupFarazSMSEnv(t, server.URL)

	err := FarazSMSSender("09120000000", "alert firing")
	if err == nil {
		t.Fatal("expected error for http failure")
	}
	httpErr, ok := err.(*FarazSMSHTTPError)
	if !ok {
		t.Fatalf("error type = %T, want *FarazSMSHTTPError", err)
	}
	if httpErr.StatusCode != http.StatusBadGateway {
		t.Errorf("status = %d, want %d", httpErr.StatusCode, http.StatusBadGateway)
	}
}

func TestFarazSMSSenderInvalidJSON(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("not-json"))
	}))
	defer server.Close()

	setupFarazSMSEnv(t, server.URL)

	err := FarazSMSSender("09120000000", "alert firing")
	if err == nil {
		t.Fatal("expected error for invalid json")
	}
	if _, ok := err.(*FarazSMSHTTPError); !ok {
		t.Fatalf("error type = %T, want *FarazSMSHTTPError", err)
	}
}

func TestFarazSMSSenderNetworkError(t *testing.T) {
	setupFarazSMSEnv(t, "http://127.0.0.1:1")

	err := FarazSMSSender("09120000000", "alert firing")
	if err == nil {
		t.Fatal("expected network error")
	}
	if _, ok := err.(*FarazSMSHTTPError); !ok {
		t.Fatalf("error type = %T, want *FarazSMSHTTPError", err)
	}
}

func TestFarazSMSDefaultBaseURL(t *testing.T) {
	viper.Reset()
	t.Setenv("FARAZSMS_BASE_URL", "")
	if got := farazSMSBaseURL(); got != "https://api.farazsms.com" {
		t.Errorf("base url = %q, want https://api.farazsms.com", got)
	}
}

func TestFarazSMSRecipients(t *testing.T) {
	got := farazSMSRecipients(" 09120000000, 09120000002 , ")
	if strings.Join(got, ",") != "09120000000,09120000002" {
		t.Errorf("recipients = %#v", got)
	}
}
