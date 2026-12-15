package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

// tokenRefused is a token endpoint's refusal, as postToken answers it.
type tokenRefused struct {
	status int
	msg    string
}

// postTokenAs requests a token using the configured Vertex AI service account.
func postTokenAs(ctx context.Context, tokenURL, ctype, bearer string, body []byte, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenURL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", ctype)
	req.Header.Set("Accept", "application/json")
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	resp, err := Keyed(http.DefaultClient).Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		var e struct {
			Error            any    `json:"error"`
			ErrorDescription string `json:"error_description"`
			Detail           string `json:"detail"`
			Message          string `json:"message"` // Connect RPC errors
		}
		_ = json.Unmarshal(b, &e)
		msg := e.ErrorDescription
		if msg == "" {
			msg = e.Detail
		}
		if msg == "" {
			msg = e.Message
		}
		if msg == "" {
			if m, ok := e.Error.(map[string]any); ok {
				msg, _ = m["message"].(string)
			} else if s, ok := e.Error.(string); ok {
				msg = s
			}
		}
		if msg == "" {
			msg = http.StatusText(resp.StatusCode)
		}
		return &tokenRefused{resp.StatusCode, msg}
	}
	return json.Unmarshal(b, out)
}

func (e *tokenRefused) Error() string {
	return fmt.Sprintf("the sign-in was refused (%d): %s", e.status, e.msg)
}
