package grok

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func homeWithLogin(t *testing.T) (string, string) {
	t.Helper()
	home := t.TempDir()
	writeHomeFile(t, home, loginFile, validLogin)
	return home, filepath.Join(home, loginFile)
}

func limitsAtHome(t *testing.T, home, body string) (contracts.LimitReport, error) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		if _, err := writer.Write([]byte(body)); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(server.Close)
	access := contracts.ProbeAccess{Getenv: func(name string) string {
		if name == envGrokHome {
			return home
		}
		return ""
	}}
	return limitsFrom(t.Context(), access, newLimitsClient(), server.URL, testNow())
}

func TestRenewedAtIsTheLoginFileModificationTime(t *testing.T) {
	home, loginPath := homeWithLogin(t)
	renewed := testNow().Add(-3 * time.Hour)
	if err := os.Chtimes(loginPath, renewed, renewed); err != nil {
		t.Fatal(err)
	}
	report, err := limitsAtHome(t, home, weeklyBilling)
	if err != nil {
		t.Fatalf("limitsFrom: %v", err)
	}
	if !report.RenewedAt.Equal(renewed) {
		t.Fatalf("RenewedAt = %v, want the login file modification time %v", report.RenewedAt, renewed)
	}
}

func TestRenewedAtIsSetWhenOnlyThePlanIsKnown(t *testing.T) {
	home, loginPath := homeWithLogin(t)
	writeHomeFile(t, home, settingsCacheFile, settingsLite)
	renewed := testNow().Add(-3 * time.Hour)
	if err := os.Chtimes(loginPath, renewed, renewed); err != nil {
		t.Fatal(err)
	}
	report, err := limitsAtHome(t, home, emptyBilling)
	if err != nil {
		t.Fatalf("limitsFrom: %v", err)
	}
	if report.Plan != "SuperGrok Lite" {
		t.Fatalf("plan = %q, want SuperGrok Lite", report.Plan)
	}
	if !report.RenewedAt.Equal(renewed) {
		t.Fatalf("RenewedAt = %v, want %v", report.RenewedAt, renewed)
	}
}
