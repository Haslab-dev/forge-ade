package quota

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestIsGLMProviderAndResolveURL(t *testing.T) {
	if !IsGLMProvider("prov-1", "Zhipu Kantor", "https://api.z.ai/api/coding/paas/v4") {
		t.Fatalf("expected api.z.ai URL to be detected as GLM provider")
	}
	if !IsGLMProvider("prov-2", "BigModel", "https://open.bigmodel.cn/api/coding/paas/v4") {
		t.Fatalf("expected bigmodel.cn URL to be detected as GLM provider")
	}
	if IsGLMProvider("openai", "OpenAI", "https://api.openai.com/v1") {
		t.Fatalf("did not expect OpenAI to be detected as GLM provider")
	}

	got := ResolveGLMQuotaURL("https://api.z.ai/api/coding/paas/v4")
	want := "https://api.z.ai/api/monitor/usage/quota/limit"
	if got != want {
		t.Fatalf("expected %s, got %s", want, got)
	}
}

func TestFetchGLMQuotaMockServer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/monitor/usage/quota/limit" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Authorization") != "Bearer sk-glm-test" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"code": 200,
			"data": {
				"limits": [
					{"type":"TOKENS_LIMIT","unit":3,"number":5,"usage":100000,"currentValue":25000,"remaining":75000,"percentage":25,"nextResetTime":1900000000000},
					{"type":"TOKENS_LIMIT","unit":6,"number":1,"usage":500000,"currentValue":100000,"remaining":400000,"percentage":20,"nextResetTime":1900000000000},
					{"type":"TIME_LIMIT","unit":5,"number":1,"usage":100,"currentValue":10,"remaining":90,"percentage":10}
				]
			}
		}`))
	}))
	defer srv.Close()

	res := FetchGLMQuota(context.Background(), "p1", "Zhipu Kantor", srv.URL+"/api/coding/paas/v4", "sk-glm-test")
	if !res.UpstreamOK || res.UpstreamError != "" {
		t.Fatalf("expected upstreamOk=true, got err=%q", res.UpstreamError)
	}
	if len(res.Limits) != 3 {
		t.Fatalf("expected 3 limits, got %d", len(res.Limits))
	}
	if lbl := FormatGLMLimitLabel(res.Limits[0], 0); lbl != "5-Hour Token Quota" {
		t.Fatalf("unexpected 5h label: %q", lbl)
	}
	if lbl := FormatGLMLimitLabel(res.Limits[1], 1); lbl != "Weekly Token Quota" {
		t.Fatalf("unexpected weekly label: %q", lbl)
	}
	if lbl := FormatGLMLimitLabel(res.Limits[2], 2); lbl != "MCP / Web Tool Quota" {
		t.Fatalf("unexpected tool label: %q", lbl)
	}

	now := time.Unix(1000, 0)
	cd := FormatGLMResetCountdown(now.Add(2*time.Hour+15*time.Minute).UnixMilli(), now)
	if cd != "resets in 2h 15m" {
		t.Fatalf("unexpected countdown: %q", cd)
	}
}
