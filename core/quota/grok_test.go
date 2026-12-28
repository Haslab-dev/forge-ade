package quota

import (
	"testing"
	"time"
)

func TestParseGrokAccountJSON(t *testing.T) {
	raw := []byte(`Finishing session…
{
  "status": "authenticated",
  "isAuthenticated": true,
  "hasAccessToken": true,
  "hasRefreshToken": true,
  "userInfo": {
    "email": "dev@example.com",
    "userId": 42,
    "firstName": "Dev",
    "lastName": "User"
  }
}`)
	info, err := ParseGrokAccountJSON(raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !info.IsAuthenticated || info.UserInfo.Email != "dev@example.com" || info.UserInfo.UserID != 42 {
		t.Fatalf("unexpected info: %+v", info)
	}
}

func TestParseGrokQuotaJSON(t *testing.T) {
	raw := []byte(`{
  "status": "ok",
  "plan": "Premium",
  "period": "weekly",
  "usedPercent": 75.47128927410617,
  "resetsAt": "2026-12-31T13:00:22Z",
  "payAsYouGo": { "mode": "unlimited", "usedCents": 0 },
  "partialFailure": null
}`)
	now := time.Date(2026, 12, 28, 6, 0, 22, 0, time.UTC)
	res, err := ParseGrokQuotaJSON(raw, now)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !res.UpstreamOK || res.Plan != "Premium" || res.Period != "weekly" {
		t.Fatalf("unexpected quota result: %+v", res)
	}
	if res.RemainingPercent < 24.5 || res.RemainingPercent > 24.6 {
		t.Fatalf("unexpected remaining pct: %.2f", res.RemainingPercent)
	}
	if got := FormatGrokResetCountdown(res.ResetsAt, now); got != "in 3d 7h" {
		t.Fatalf("expected 'in 3d 7h', got %q", got)
	}
}
