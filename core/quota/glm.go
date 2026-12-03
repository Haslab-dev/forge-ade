package quota

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// GLMQuotaLimitItem represents a single quota window returned by Z.AI / BigModel monitor API.
type GLMQuotaLimitItem struct {
	Type          string  `json:"type"`
	Unit          int     `json:"unit"`
	Number        int     `json:"number"`
	Usage         float64 `json:"usage"`
	CurrentValue  float64 `json:"currentValue"`
	Remaining     float64 `json:"remaining"`
	Percentage    float64 `json:"percentage"`
	NextResetTime int64   `json:"nextResetTime"`
}

// GLMQuotaResult holds live quota data for a Zhipu / Z.AI Coding Plan provider.
type GLMQuotaResult struct {
	ProviderID    string              `json:"providerId"`
	ProviderName  string              `json:"providerName"`
	Endpoint      string              `json:"endpoint"`
	UpstreamOK    bool                `json:"upstreamOk"`
	UpstreamError string              `json:"upstreamError,omitempty"`
	Limits        []GLMQuotaLimitItem `json:"limits,omitempty"`
	FetchedAt     time.Time           `json:"fetchedAt"`
}

// IsGLMProvider reports whether a provider profile points to Zhipu / Z.AI / BigModel.
func IsGLMProvider(id, name, baseURL string) bool {
	lowURL := strings.ToLower(strings.TrimSpace(baseURL))
	lowName := strings.ToLower(strings.TrimSpace(name))
	lowID := strings.ToLower(strings.TrimSpace(id))
	return strings.Contains(lowURL, "z.ai") ||
		strings.Contains(lowURL, "bigmodel.cn") ||
		strings.Contains(lowName, "zhipu") ||
		strings.Contains(lowName, "z.ai") ||
		strings.Contains(lowName, "glm") ||
		strings.Contains(lowID, "zhipu") ||
		strings.Contains(lowID, "glm")
}

// ResolveGLMQuotaURL derives the /api/monitor/usage/quota/limit endpoint from a provider BaseURL.
func ResolveGLMQuotaURL(baseURL string) string {
	trimmed := strings.TrimSpace(baseURL)
	if trimmed != "" {
		if u, err := url.Parse(trimmed); err == nil && u.Scheme != "" && u.Host != "" {
			return fmt.Sprintf("%s://%s/api/monitor/usage/quota/limit", u.Scheme, u.Host)
		}
	}
	return "https://api.z.ai/api/monitor/usage/quota/limit"
}

// FetchGLMQuota queries the Z.AI / BigModel coding plan quota monitoring endpoint.
func FetchGLMQuota(ctx context.Context, providerID, providerName, baseURL, apiKey string) *GLMQuotaResult {
	endpoint := ResolveGLMQuotaURL(baseURL)
	res := &GLMQuotaResult{
		ProviderID:   providerID,
		ProviderName: providerName,
		Endpoint:     endpoint,
		FetchedAt:    time.Now(),
	}
	trimmedKey := strings.TrimSpace(apiKey)
	if trimmedKey == "" {
		res.UpstreamError = "API key is missing"
		return res
	}

	client := &http.Client{Timeout: 10 * time.Second}
	// Z.AI monitor endpoint accepts Bearer token in some setups and raw token in others.
	authHeaders := []string{"Bearer " + trimmedKey, trimmedKey}

	var lastStatus int
	var lastErr string
	for idx, authVal := range authHeaders {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			res.UpstreamError = err.Error()
			return res
		}
		req.Header.Set("Authorization", authVal)
		req.Header.Set("Accept", "application/json")

		resp, err := client.Do(req)
		if err != nil {
			res.UpstreamError = err.Error()
			return res
		}
		bodyBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
		resp.Body.Close()

		lastStatus = resp.StatusCode
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			lastErr = fmt.Sprintf("HTTP %d", resp.StatusCode)
			if idx == 0 {
				continue
			}
			res.UpstreamError = lastErr
			return res
		}
		if resp.StatusCode >= 400 {
			res.UpstreamError = fmt.Sprintf("HTTP %d", resp.StatusCode)
			return res
		}

		limits, err := parseGLMQuotaLimits(bodyBytes)
		if err != nil {
			res.UpstreamError = err.Error()
			return res
		}
		res.UpstreamOK = true
		res.Limits = limits
		return res
	}

	if lastErr != "" {
		res.UpstreamError = lastErr
	} else if lastStatus >= 400 {
		res.UpstreamError = fmt.Sprintf("HTTP %d", lastStatus)
	}
	return res
}

func parseGLMQuotaLimits(body []byte) ([]GLMQuotaLimitItem, error) {
	var envelope struct {
		Data struct {
			Limits []GLMQuotaLimitItem `json:"limits"`
		} `json:"data"`
		Limits []GLMQuotaLimitItem `json:"limits"`
		Msg    string              `json:"msg"`
		Error  string              `json:"error"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return nil, fmt.Errorf("invalid upstream JSON")
	}
	if len(envelope.Data.Limits) > 0 {
		return envelope.Data.Limits, nil
	}
	if len(envelope.Limits) > 0 {
		return envelope.Limits, nil
	}
	if envelope.Error != "" {
		return nil, fmt.Errorf("%s", envelope.Error)
	}
	if envelope.Msg != "" && strings.ToLower(envelope.Msg) != "success" && strings.ToLower(envelope.Msg) != "ok" {
		return nil, fmt.Errorf("%s", envelope.Msg)
	}
	return nil, nil
}

// FormatGLMLimitLabel returns a human-readable label for a GLM quota window.
func FormatGLMLimitLabel(item GLMQuotaLimitItem, index int) string {
	isCredit := item.Type == "CREDIT_LIMIT"
	noun := "Token"
	if isCredit {
		noun = "Credit"
	}
	if item.Type == "TOKENS_LIMIT" || isCredit {
		switch item.Unit {
		case 3:
			n := item.Number
			if n <= 0 {
				n = 5
			}
			return fmt.Sprintf("%d-Hour %s Quota", n, noun)
		case 6:
			if item.Number <= 1 {
				return fmt.Sprintf("Weekly %s Quota", noun)
			}
			return fmt.Sprintf("%d-Week %s Quota", item.Number, noun)
		case 4, 5:
			n := item.Number
			if n <= 0 {
				n = 1
			}
			return fmt.Sprintf("%d-Day %s Quota", n, noun)
		default:
			return fmt.Sprintf("%s Quota Window", noun)
		}
	}
	if item.Type == "TIME_LIMIT" {
		return "MCP / Web Tool Quota"
	}
	if item.Type != "" {
		return item.Type
	}
	return fmt.Sprintf("Quota Window #%d", index+1)
}

// FormatGLMResetCountdown formats the ms timestamp until reset as a concise countdown.
func FormatGLMResetCountdown(nextResetMs int64, now time.Time) string {
	if nextResetMs <= 0 {
		return ""
	}
	resetAt := time.UnixMilli(nextResetMs)
	diff := resetAt.Sub(now)
	if diff <= 0 {
		return "resetting soon"
	}
	secs := int(diff.Seconds())
	if secs < 60 {
		return fmt.Sprintf("resets in %ds", secs)
	}
	mins := secs / 60
	if mins < 60 {
		return fmt.Sprintf("resets in %dm", mins)
	}
	hrs := mins / 60
	remMins := mins % 60
	if hrs < 24 {
		return fmt.Sprintf("resets in %dh %dm", hrs, remMins)
	}
	days := hrs / 24
	return fmt.Sprintf("resets in %dd %dh", days, hrs%24)
}
