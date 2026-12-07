package grok

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const (
	testLoginKey     = "k-secret-value"
	validLogin       = `{"default":{"key":"k-secret-value","expires_at":"2027-01-01T00:00:00Z"}}`
	settingsLite     = `{"payload":"{\"settings\":{\"subscription_tier_display\":\"SuperGrok Lite\"}}"}`
	weeklyBilling    = `{"config":{"currentPeriod":{"type":"USAGE_PERIOD_TYPE_WEEKLY","start":"2026-12-02T10:07:42.368+00:00","end":"2026-12-09T10:07:42.368+00:00"},"creditUsagePercent":1.0}}`
	monthlyBilling   = `{"config":{"currentPeriod":{"type":"USAGE_PERIOD_TYPE_MONTHLY","start":"2026-12-01T00:00:00+00:00","end":"2027-01-01T00:00:00+00:00"},"creditUsagePercent":40}}`
	unknownPeriod    = `{"config":{"currentPeriod":{"type":"USAGE_PERIOD_TYPE_DAILY","start":"2026-12-07T00:00:00+00:00","end":"2026-12-08T00:00:00+00:00"},"creditUsagePercent":5}}`
	noPercentBilling = `{"config":{"currentPeriod":{"type":"USAGE_PERIOD_TYPE_WEEKLY","start":"2026-12-02T10:07:42+00:00","end":"2026-12-09T10:07:42+00:00"}}}`
	overBilling      = `{"config":{"currentPeriod":{"type":"USAGE_PERIOD_TYPE_WEEKLY","start":"2026-12-02T10:07:42+00:00","end":"2026-12-09T10:07:42+00:00"},"creditUsagePercent":140}}`
	negativeBilling  = `{"config":{"currentPeriod":{"type":"USAGE_PERIOD_TYPE_WEEKLY","start":"2026-12-02T10:07:42+00:00","end":"2026-12-09T10:07:42+00:00"},"creditUsagePercent":-3}}`
	emptyBilling     = `{"config":{}}`
	reversedBilling  = `{"config":{"currentPeriod":{"type":"USAGE_PERIOD_TYPE_WEEKLY","start":"2026-12-09T10:07:42+00:00","end":"2026-12-02T10:07:42+00:00"},"creditUsagePercent":5}}`
)

func testNow() time.Time {
	return time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
}

type limitsOutcome struct {
	report  contracts.LimitReport
	err     error
	header  http.Header
	request int
}

func runLimits(t *testing.T, files map[string]string, status int, body string) limitsOutcome {
	t.Helper()
	home := t.TempDir()
	for name, content := range files {
		writeHomeFile(t, home, name, content)
	}
	var outcome limitsOutcome
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		outcome.request++
		outcome.header = request.Header.Clone()
		writer.WriteHeader(status)
		if _, err := writer.Write([]byte(body)); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(server.Close)
	access := contracts.ProbeAccess{Getenv: func(name string) string {
		if name == contracts.EnvGrokHome {
			return home
		}
		return ""
	}}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	outcome.report, outcome.err = limitsFrom(ctx, access, newLimitsClient(), server.URL, testNow())
	return outcome
}

func writeHomeFile(t *testing.T, home, name, content string) {
	t.Helper()
	path := filepath.Join(home, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func sameLimits(got, want []contracts.Limit) bool {
	return slices.EqualFunc(got, want, func(a, b contracts.Limit) bool {
		return a.Window == b.Window && a.Scope == b.Scope && a.UsedPercent == b.UsedPercent && a.ResetsAt.Equal(b.ResetsAt) && a.Span == b.Span
	})
}

func TestLimitsReadsThePlanAndTheWindow(t *testing.T) {
	weekEnd := time.Date(2026, 12, 9, 10, 7, 42, 368000000, time.UTC)
	wholeWeekEnd := time.Date(2026, 12, 9, 10, 7, 42, 0, time.UTC)
	weekSpan := 7 * 24 * time.Hour
	tests := []struct {
		name       string
		files      map[string]string
		body       string
		wantPlan   string
		wantLimits []contracts.Limit
	}{
		{
			name:       "weekly window with plan",
			files:      map[string]string{loginFile: validLogin, settingsCacheFile: settingsLite},
			body:       weeklyBilling,
			wantPlan:   "SuperGrok Lite",
			wantLimits: []contracts.Limit{{Window: contracts.LimitWeekly, UsedPercent: 1, ResetsAt: weekEnd, Span: weekSpan}},
		},
		{
			name:       "monthly window",
			files:      map[string]string{loginFile: validLogin},
			body:       monthlyBilling,
			wantLimits: []contracts.Limit{{Window: contracts.LimitMonthly, UsedPercent: 40, ResetsAt: time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), Span: 31 * 24 * time.Hour}},
		},
		{
			name:     "plan without quota",
			files:    map[string]string{loginFile: validLogin, settingsCacheFile: settingsLite},
			body:     unknownPeriod,
			wantPlan: "SuperGrok Lite",
		},
		{
			name:       "missing percent reads as zero",
			files:      map[string]string{loginFile: validLogin},
			body:       noPercentBilling,
			wantLimits: []contracts.Limit{{Window: contracts.LimitWeekly, UsedPercent: 0, ResetsAt: wholeWeekEnd, Span: weekSpan}},
		},
		{
			name:       "percent above full is clamped",
			files:      map[string]string{loginFile: validLogin},
			body:       overBilling,
			wantLimits: []contracts.Limit{{Window: contracts.LimitWeekly, UsedPercent: 100, ResetsAt: wholeWeekEnd, Span: weekSpan}},
		},
		{
			name:       "negative percent is clamped",
			files:      map[string]string{loginFile: validLogin},
			body:       negativeBilling,
			wantLimits: []contracts.Limit{{Window: contracts.LimitWeekly, UsedPercent: 0, ResetsAt: wholeWeekEnd, Span: weekSpan}},
		},
		{
			name:       "end before start has no span",
			files:      map[string]string{loginFile: validLogin},
			body:       reversedBilling,
			wantLimits: []contracts.Limit{{Window: contracts.LimitWeekly, UsedPercent: 5, ResetsAt: time.Date(2026, 12, 2, 10, 7, 42, 0, time.UTC), Span: 0}},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			outcome := runLimits(t, test.files, http.StatusOK, test.body)
			if outcome.err != nil {
				t.Fatalf("limits error = %v, want nil", outcome.err)
			}
			if outcome.report.Plan != test.wantPlan {
				t.Fatalf("plan = %q, want %q", outcome.report.Plan, test.wantPlan)
			}
			if !sameLimits(outcome.report.Limits, test.wantLimits) {
				t.Fatalf("limits = %+v, want %+v", outcome.report.Limits, test.wantLimits)
			}
		})
	}
}

func TestLimitsUnavailableWhenNeitherPlanNorLimit(t *testing.T) {
	tests := []struct {
		name   string
		files  map[string]string
		status int
		body   string
	}{
		{name: "no login file", files: make(map[string]string), status: http.StatusOK, body: weeklyBilling},
		{name: "empty key", files: map[string]string{loginFile: `{"default":{"key":"","expires_at":"2027-01-01T00:00:00Z"}}`}, status: http.StatusOK, body: weeklyBilling},
		{name: "expired login", files: map[string]string{loginFile: `{"default":{"key":"k","expires_at":"2026-12-06T00:00:00Z"}}`}, status: http.StatusOK, body: weeklyBilling},
		{name: "expiry missing", files: map[string]string{loginFile: `{"default":{"key":"k"}}`}, status: http.StatusOK, body: weeklyBilling},
		{name: "expiry unreadable", files: map[string]string{loginFile: `{"default":{"key":"k","expires_at":"tomorrow"}}`}, status: http.StatusOK, body: weeklyBilling},
		{name: "refused as forbidden", files: map[string]string{loginFile: validLogin}, status: http.StatusForbidden, body: ""},
		{name: "no plan and no window", files: map[string]string{loginFile: validLogin}, status: http.StatusOK, body: emptyBilling},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			outcome := runLimits(t, test.files, test.status, test.body)
			if !errors.Is(outcome.err, contracts.ErrLimitsUnavailable) {
				t.Fatalf("error = %v, want ErrLimitsUnavailable", outcome.err)
			}
		})
	}
}

func TestLimitsRefusedCredentialsAreTold(t *testing.T) {
	unauthorized := runLimits(t, map[string]string{loginFile: validLogin}, http.StatusUnauthorized, "")
	if !errors.Is(unauthorized.err, contracts.ErrLimitsUnavailable) || !errors.Is(unauthorized.err, contracts.ErrLimitsUnauthorized) {
		t.Fatalf("401 error = %v, want ErrLimitsUnavailable and ErrLimitsUnauthorized", unauthorized.err)
	}
	forbidden := runLimits(t, map[string]string{loginFile: validLogin}, http.StatusForbidden, "")
	if !errors.Is(forbidden.err, contracts.ErrLimitsUnavailable) {
		t.Fatalf("403 error = %v, want ErrLimitsUnavailable", forbidden.err)
	}
	if errors.Is(forbidden.err, contracts.ErrLimitsUnauthorized) {
		t.Fatalf("403 error = %v, must not match ErrLimitsUnauthorized", forbidden.err)
	}
}

func TestLimitsSendsTheFirstUsableLogin(t *testing.T) {
	login := `{"a":{"key":"k-expired","expires_at":"2026-12-06T00:00:00Z"},"b":{"key":"k-valid","expires_at":"2027-01-01T00:00:00Z"},"c":{"key":"k-later","expires_at":"2027-01-01T00:00:00Z"}}`
	outcome := runLimits(t, map[string]string{loginFile: login}, http.StatusOK, weeklyBilling)
	if outcome.err != nil {
		t.Fatal(outcome.err)
	}
	if got := outcome.header.Get("Authorization"); got != "Bearer k-valid" {
		t.Fatalf("Authorization = %q, want the entry still valid", got)
	}
}

func TestLimitsSurvivesTruncatedSidecarFiles(t *testing.T) {
	outcome := runLimits(t, map[string]string{loginFile: validLogin, settingsCacheFile: `{"payload":"{\"settings\"`}, http.StatusOK, weeklyBilling)
	if outcome.err != nil {
		t.Fatalf("limits error = %v, want the window without the plan", outcome.err)
	}
	if outcome.report.Plan != "" {
		t.Fatalf("plan = %q, want none from a truncated settings cache", outcome.report.Plan)
	}
	if len(outcome.report.Limits) != 1 {
		t.Fatalf("limits = %+v, want the weekly window", outcome.report.Limits)
	}

	outcome = runLimits(t, map[string]string{loginFile: validLogin, versionFile: `{"version":"1.0`}, http.StatusOK, weeklyBilling)
	if outcome.err != nil {
		t.Fatal(outcome.err)
	}
	if got := outcome.header.Get("X-Grok-Client-Version"); got != fallbackVersion {
		t.Fatalf("X-Grok-Client-Version = %q, want the fallback for a truncated version file", got)
	}
}

func TestLimitsSkipsTheRequestWithoutAUsableLogin(t *testing.T) {
	outcome := runLimits(t, map[string]string{loginFile: `{"default":{"key":"k","expires_at":"2026-12-06T00:00:00Z"}}`}, http.StatusOK, weeklyBilling)
	if outcome.request != 0 {
		t.Fatalf("requests = %d, want none for an expired login", outcome.request)
	}
}

func TestLimitsFailsOrdinarilyOnServerErrors(t *testing.T) {
	outcome := runLimits(t, map[string]string{loginFile: validLogin}, http.StatusInternalServerError, "boom")
	if outcome.err == nil || errors.Is(outcome.err, contracts.ErrLimitsUnavailable) {
		t.Fatalf("error = %v, want an ordinary failure", outcome.err)
	}
	if strings.Contains(outcome.err.Error(), testLoginKey) {
		t.Fatalf("error %q leaks the login key", outcome.err)
	}
}

func TestLimitsUnreadableLoginIsUnavailable(t *testing.T) {
	outcome := runLimits(t, map[string]string{loginFile + "/entry": testLoginKey}, http.StatusOK, weeklyBilling)
	if !errors.Is(outcome.err, contracts.ErrLimitsUnavailable) {
		t.Fatalf("error = %v, want ErrLimitsUnavailable for an unreadable auth.json", outcome.err)
	}
	if strings.Contains(outcome.err.Error(), testLoginKey) {
		t.Fatalf("error %q leaks the login key", outcome.err)
	}
	if outcome.request != 0 {
		t.Fatalf("billing was called %d times without a login", outcome.request)
	}
}

func TestLimitsHidesAMalformedLogin(t *testing.T) {
	outcome := runLimits(t, map[string]string{loginFile: `{"default":{"key":"` + testLoginKey + `"`}, http.StatusOK, weeklyBilling)
	if !errors.Is(outcome.err, errMalformedLogin) || !errors.Is(outcome.err, contracts.ErrLimitsUnavailable) {
		t.Fatalf("error = %v, want errMalformedLogin within ErrLimitsUnavailable", outcome.err)
	}
	if strings.Contains(outcome.err.Error(), testLoginKey) {
		t.Fatalf("error %q leaks the login key", outcome.err)
	}
}

func TestLimitsDoesNotFollowRedirects(t *testing.T) {
	outcome := runLimits(t, map[string]string{loginFile: validLogin}, http.StatusFound, "")
	if !errors.Is(outcome.err, errBillingStatus) {
		t.Fatalf("error = %v, want errBillingStatus for a redirect", outcome.err)
	}
	if outcome.request != 1 {
		t.Fatalf("requests = %d, want the redirect left unfollowed", outcome.request)
	}
}

func TestLimitsPicksTheFirstKeyedLoginInKeyOrder(t *testing.T) {
	login := `{"zeta":{"key":"k-zeta","expires_at":"2027-01-01T00:00:00Z"},"alpha":{"key":"","expires_at":"2027-01-01T00:00:00Z"},"beta":{"key":"k-beta","expires_at":"2027-01-01T00:00:00Z"}}`
	outcome := runLimits(t, map[string]string{loginFile: login}, http.StatusOK, weeklyBilling)
	if outcome.err != nil {
		t.Fatal(outcome.err)
	}
	if got := outcome.header.Get("Authorization"); got != "Bearer k-beta" {
		t.Fatalf("Authorization = %q, want the beta entry", got)
	}
}

func TestLimitsSendsTheCLIHeaders(t *testing.T) {
	tests := []struct {
		name      string
		files     map[string]string
		wantAgent string
		wantVer   string
	}{
		{name: "version from the home", files: map[string]string{loginFile: validLogin, versionFile: `{"version":"1.0.92"}`}, wantAgent: "grok-cli/1.0.92", wantVer: "1.0.92"},
		{name: "fallback without version file", files: map[string]string{loginFile: validLogin}, wantAgent: "grok-cli/" + fallbackVersion, wantVer: fallbackVersion},
		{name: "fallback on empty version", files: map[string]string{loginFile: validLogin, versionFile: `{"version":""}`}, wantAgent: "grok-cli/" + fallbackVersion, wantVer: fallbackVersion},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			outcome := runLimits(t, test.files, http.StatusOK, weeklyBilling)
			if outcome.err != nil {
				t.Fatal(outcome.err)
			}
			checks := map[string]string{
				"Authorization":         "Bearer " + testLoginKey,
				"X-Xai-Token-Auth":      "xai-grok-cli",
				"X-Grok-Client-Version": test.wantVer,
				"User-Agent":            test.wantAgent,
			}
			for header, want := range checks {
				if got := outcome.header.Get(header); got != want {
					t.Fatalf("%s = %q, want %q", header, got, want)
				}
			}
		})
	}
}

func TestLimitsFromGrokHomeEnv(t *testing.T) {
	if got := grokHome(func(name string) string {
		if name == contracts.EnvGrokHome {
			return "/profile/home"
		}
		return ""
	}); got != "/profile/home" {
		t.Fatalf("grokHome = %q, want the GROK_HOME override", got)
	}
}
