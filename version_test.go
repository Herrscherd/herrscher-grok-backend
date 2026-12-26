package grok

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func fakeGrokWithVersion(t *testing.T, version string) string {
	t.Helper()
	return writeStubScript(t, `if [ "$1" = --version ]; then printf '%s\n' '`+version+`'; exit 0; fi
if [ "$1" = models ]; then printf '%s' '`+signedInListing+`'; exit 0; fi
exit 1`)
}

func TestProbeReportsTheVersionTheCLIPrints(t *testing.T) {
	report := runProbe(t, fakeGrokWithVersion(t, "grok 0.1.42"), false)
	if report.State != contracts.HealthOK || report.Version != "0.1.42" {
		t.Fatalf("report = %+v, want OK with version 0.1.42", report)
	}
}

func TestProbeVersionIsEmptyWhenTheOutputHasNoNumber(t *testing.T) {
	report := runProbe(t, fakeGrokWithVersion(t, "unexpected"), false)
	if report.State != contracts.HealthOK || report.Version != "" {
		t.Fatalf("report = %+v, want OK with no version", report)
	}
}
