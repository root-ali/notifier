package sender

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/spf13/viper"
)

const (
	farazSMSDefaultBaseURL = "https://api.farazsms.com"
	farazSMSSimplePath     = "/ws/v1/sms/simple"
	farazSMSNumberFormat   = "english"
)

// FarazSMSAPIError is returned when Faraz SMS accepts the HTTP request but
// reports an application-level failure in the JSON body.
type FarazSMSAPIError struct {
	Status  string
	Message string
}

func (e *FarazSMSAPIError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return fmt.Sprintf("farazsms api error: status %s", e.Status)
}

// FarazSMSHTTPError is returned when the Faraz SMS HTTP call fails or the
// response status is not successful.
type FarazSMSHTTPError struct {
	StatusCode int
	Body       string
	Err        error
}

func (e *FarazSMSHTTPError) Error() string {
	if e.Err != nil {
		return e.Err.Error()
	}
	if e.Body != "" {
		return fmt.Sprintf("farazsms http error: status %d: %s", e.StatusCode, e.Body)
	}
	return fmt.Sprintf("farazsms http error: status %d", e.StatusCode)
}

func (e *FarazSMSHTTPError) Unwrap() error {
	return e.Err
}

type farazSMSSimpleRequest struct {
	Text         string   `json:"text"`
	Recipients   []string `json:"recipients"`
	LineNumber   string   `json:"line_number"`
	NumberFormat string   `json:"number_format"`
}

type farazSMSSimpleResponse struct {
	Status  string          `json:"status"`
	Message json.RawMessage `json:"message"`
	Data    json.RawMessage `json:"data"`
}

type farazSMSSimpleData struct {
	ID     int64  `json:"id"`
	Type   string `json:"type"`
	Status string `json:"status"`
}

func farazSMSConfigValue(key string) string {
	viper.BindEnv(key)
	value := viper.Get(key)
	if value == nil {
		return ""
	}
	return fmt.Sprintf("%v", value)
}

func farazSMSBaseURL() string {
	baseURL := strings.TrimRight(farazSMSConfigValue("FARAZSMS_BASE_URL"), "/")
	if baseURL == "" {
		return farazSMSDefaultBaseURL
	}
	return baseURL
}

func farazSMSRecipients(receiver string) []string {
	parts := strings.Split(receiver, ",")
	recipients := make([]string, 0, len(parts))
	for _, part := range parts {
		recipient := strings.TrimSpace(part)
		if recipient != "" {
			recipients = append(recipients, recipient)
		}
	}
	return recipients
}

func farazSMSMessageText(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var text string
	if err := json.Unmarshal(raw, &text); err == nil {
		return text
	}
	return string(raw)
}

func FarazSMSSender(receiver string, message string) error {
	apiKey := farazSMSConfigValue("FARAZSMS_API_KEY")
	lineNumber := farazSMSConfigValue("FARAZSMS_LINE_NUMBER")
	recipients := farazSMSRecipients(receiver)

	payload, err := json.Marshal(farazSMSSimpleRequest{
		Text:         message,
		Recipients:   recipients,
		LineNumber:   lineNumber,
		NumberFormat: farazSMSNumberFormat,
	})
	if err != nil {
		fmt.Println(err.Error())
		return err
	}

	req, err := http.NewRequest(http.MethodPost, farazSMSBaseURL()+farazSMSSimplePath, bytes.NewBuffer(payload))
	if err != nil {
		httpErr := &FarazSMSHTTPError{Err: err}
		fmt.Println(httpErr.Error())
		return httpErr
	}
	req.Header.Set("Api-Key", apiKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		httpErr := &FarazSMSHTTPError{Err: err}
		fmt.Println(httpErr.Error())
		return httpErr
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		httpErr := &FarazSMSHTTPError{StatusCode: resp.StatusCode, Err: err}
		fmt.Println(httpErr.Error())
		return httpErr
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		httpErr := &FarazSMSHTTPError{StatusCode: resp.StatusCode, Body: strings.TrimSpace(string(body))}
		var apiResp farazSMSSimpleResponse
		if json.Unmarshal(body, &apiResp) == nil {
			if msg := farazSMSMessageText(apiResp.Message); msg != "" {
				apiErr := &FarazSMSAPIError{Status: apiResp.Status, Message: msg}
				fmt.Println(apiErr.Error())
				return apiErr
			}
		}
		fmt.Println(httpErr.Error())
		return httpErr
	}

	var apiResp farazSMSSimpleResponse
	if err := json.Unmarshal(body, &apiResp); err != nil {
		httpErr := &FarazSMSHTTPError{StatusCode: resp.StatusCode, Body: strings.TrimSpace(string(body)), Err: err}
		fmt.Println(httpErr.Error())
		return httpErr
	}

	if apiResp.Status != "success" {
		apiErr := &FarazSMSAPIError{Status: apiResp.Status, Message: farazSMSMessageText(apiResp.Message)}
		fmt.Println(apiErr.Error())
		return apiErr
	}

	var data farazSMSSimpleData
	if len(apiResp.Data) > 0 && string(apiResp.Data) != "null" {
		_ = json.Unmarshal(apiResp.Data, &data)
	}
	fmt.Println("MessageID 	= ", data.ID)

	return nil
}
