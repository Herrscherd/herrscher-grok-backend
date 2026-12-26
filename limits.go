package grok

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const (
	limitsBaseURL       = "https://cli-chat-proxy.grok.com"
	billingPath         = "/v1/billing?format=credits"
	limitsTimeout       = 15 * time.Second
	limitsMaxBodyBytes  = 1 << 20
	loginFile           = "auth.json"
	settingsCacheFile   = "settings_cache.json"
	versionFile         = "version.json"
	fallbackVersion     = "0.0.0"
	cliAuthHeader       = "X-Xai-Token-Auth"
	cliAuthValue        = "xai-grok-cli"
	clientVersionHeader = "X-Grok-Client-Version"
	periodWeekly        = "USAGE_PERIOD_TYPE_WEEKLY"
	periodMonthly       = "USAGE_PERIOD_TYPE_MONTHLY"
	fullPercent         = 100
)

var (
	errBillingStatus  = errors.New("grok billing refused the request")
	errMalformedLogin = errors.New("grok auth.json is malformed")
)

type loginEntry struct {
	Key       string `json:"key"`
	ExpiresAt string `json:"expires_at"`
}

type settingsCache struct {
	Payload string `json:"payload"`
}

type settingsPayload struct {
	Settings struct {
		SubscriptionTierDisplay string `json:"subscription_tier_display"`
	} `json:"settings"`
}

type versionDocument struct {
	Version string `json:"version"`
}

type billingResponse struct {
	Config struct {
		CreditUsagePercent *float64       `json:"creditUsagePercent"`
		CurrentPeriod      *billingPeriod `json:"currentPeriod"`
	} `json:"config"`
}

type billingPeriod struct {
	Type  string `json:"type"`
	Start string `json:"start"`
	End   string `json:"end"`
}

func limits(ctx context.Context, access contracts.ProbeAccess) (contracts.LimitReport, error) {
	return limitsFrom(ctx, access, newLimitsClient(), limitsBaseURL, time.Now())
}

func newLimitsClient() *http.Client {
	return &http.Client{
		Timeout:       limitsTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

func limitsFrom(ctx context.Context, access contracts.ProbeAccess, client *http.Client, baseURL string, now time.Time) (contracts.LimitReport, error) {
	home := grokHome(access.Getenv)
	key, renewedAt, err := readLoginKey(home, now)
	if err != nil {
		return contracts.LimitReport{}, err
	}
	plan := readPlan(home)
	version := readVersion(home)
	billing, err := fetchBilling(ctx, client, baseURL, key, version)
	if err != nil {
		return contracts.LimitReport{}, err
	}
	found, err := billingLimits(billing)
	if err != nil {
		return contracts.LimitReport{}, err
	}
	report := contracts.LimitReport{Plan: plan, Limits: found, RenewedAt: renewedAt}
	if report.Plan == "" && len(report.Limits) == 0 {
		return contracts.LimitReport{}, contracts.ErrLimitsUnavailable
	}
	return report, nil
}

func grokHome(getenv func(string) string) string {
	if getenv == nil {
		getenv = os.Getenv
	}
	if home := getenv(envGrokHome); home != "" {
		return home
	}
	userHome, err := os.UserHomeDir()
	if err != nil {
		return grokDirName
	}
	return filepath.Join(userHome, grokDirName)
}

func readHomeFile(home, name string) ([]byte, error) {
	data, err := fs.ReadFile(os.DirFS(home), name)
	if err != nil {
		return nil, fmt.Errorf("read grok home: %w", err)
	}
	return data, nil
}

func readLoginFile(home string) ([]byte, time.Time, error) {
	file, err := os.DirFS(home).Open(loginFile)
	if err != nil {
		return nil, time.Time{}, fmt.Errorf("read grok home: %w", err)
	}
	defer closeLoginFile(file)
	info, err := file.Stat()
	if err != nil {
		return nil, time.Time{}, fmt.Errorf("read grok home: %w", err)
	}
	data, err := io.ReadAll(file)
	if err != nil {
		return nil, time.Time{}, fmt.Errorf("read grok home: %w", err)
	}
	return data, info.ModTime(), nil
}

func closeLoginFile(file fs.File) {
	if err := file.Close(); err != nil {
		slog.Warn("closing grok login file", "error", err)
	}
}

func readLoginKey(home string, now time.Time) (string, time.Time, error) {
	data, modTime, err := readLoginFile(home)
	if errors.Is(err, fs.ErrNotExist) {
		return "", time.Time{}, contracts.ErrLimitsUnavailable
	}
	if err != nil {
		return "", time.Time{}, fmt.Errorf("%w: %w", contracts.ErrLimitsUnavailable, err)
	}
	var entries map[string]loginEntry
	if json.Unmarshal(data, &entries) != nil {
		return "", time.Time{}, fmt.Errorf("%w: %w", contracts.ErrLimitsUnavailable, errMalformedLogin)
	}
	key, ok := firstUsableLogin(entries, now)
	if !ok {
		return "", time.Time{}, contracts.ErrLimitsUnavailable
	}
	return key, modTime, nil
}

func firstUsableLogin(entries map[string]loginEntry, now time.Time) (string, bool) {
	for _, name := range slices.Sorted(maps.Keys(entries)) {
		entry := entries[name]
		if entry.Key == "" {
			continue
		}
		expiresAt, err := time.Parse(time.RFC3339, entry.ExpiresAt)
		if err != nil || !now.Before(expiresAt) {
			continue
		}
		return entry.Key, true
	}
	return "", false
}

func readPlan(home string) string {
	data, err := readHomeFile(home, settingsCacheFile)
	if err != nil {
		return ""
	}
	var cache settingsCache
	if json.Unmarshal(data, &cache) != nil || cache.Payload == "" {
		return ""
	}
	var payload settingsPayload
	if json.Unmarshal([]byte(cache.Payload), &payload) != nil {
		return ""
	}
	return strings.TrimSpace(payload.Settings.SubscriptionTierDisplay)
}

func readVersion(home string) string {
	data, err := readHomeFile(home, versionFile)
	if err != nil {
		return fallbackVersion
	}
	var document versionDocument
	if json.Unmarshal(data, &document) != nil || document.Version == "" {
		return fallbackVersion
	}
	return document.Version
}

func fetchBilling(ctx context.Context, client *http.Client, baseURL, key, version string) (billingResponse, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+billingPath, http.NoBody)
	if err != nil {
		return billingResponse{}, fmt.Errorf("build grok billing request: %w", err)
	}
	request.Header.Set("Authorization", "Bearer "+key)
	request.Header.Set(cliAuthHeader, cliAuthValue)
	request.Header.Set(clientVersionHeader, version)
	request.Header.Set("User-Agent", "grok-cli/"+version)
	response, err := client.Do(request)
	if err != nil {
		return billingResponse{}, fmt.Errorf("read grok billing: %w", err)
	}
	billing, decodeErr := decodeBilling(response)
	if closeErr := response.Body.Close(); closeErr != nil && decodeErr == nil {
		return billingResponse{}, fmt.Errorf("close grok billing response: %w", closeErr)
	}
	return billing, decodeErr
}

func decodeBilling(response *http.Response) (billingResponse, error) {
	switch {
	case response.StatusCode == http.StatusUnauthorized:
		return billingResponse{}, fmt.Errorf("%w: %w: %s", contracts.ErrLimitsUnavailable, contracts.ErrLimitsUnauthorized, response.Status)
	case response.StatusCode == http.StatusForbidden:
		return billingResponse{}, fmt.Errorf("%w: %s", contracts.ErrLimitsUnavailable, response.Status)
	case response.StatusCode < http.StatusOK, response.StatusCode >= http.StatusMultipleChoices:
		return billingResponse{}, fmt.Errorf("%w: %s", errBillingStatus, response.Status)
	}
	var billing billingResponse
	if err := json.NewDecoder(io.LimitReader(response.Body, limitsMaxBodyBytes)).Decode(&billing); err != nil {
		return billingResponse{}, fmt.Errorf("decode grok billing: %w", err)
	}
	return billing, nil
}

func billingLimits(billing billingResponse) ([]contracts.Limit, error) {
	period := billing.Config.CurrentPeriod
	if period == nil {
		return nil, nil
	}
	window, known := billingWindow(period.Type)
	if !known {
		return nil, nil
	}
	start, err := time.Parse(time.RFC3339, period.Start)
	if err != nil {
		return nil, fmt.Errorf("decode grok billing period start: %w", err)
	}
	end, err := time.Parse(time.RFC3339, period.End)
	if err != nil {
		return nil, fmt.Errorf("decode grok billing period end: %w", err)
	}
	used := 0.0
	if billing.Config.CreditUsagePercent != nil {
		used = *billing.Config.CreditUsagePercent
	}
	return []contracts.Limit{{
		Window:      window,
		UsedPercent: min(max(used, 0), fullPercent),
		ResetsAt:    end,
		Span:        max(end.Sub(start), 0),
	}}, nil
}

func billingWindow(periodType string) (contracts.LimitWindow, bool) {
	switch periodType {
	case periodWeekly:
		return contracts.LimitWeekly, true
	case periodMonthly:
		return contracts.LimitMonthly, true
	}
	return 0, false
}
