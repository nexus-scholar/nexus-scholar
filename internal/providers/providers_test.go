package providers

import (
	"net/http"
	"testing"
	"time"
)

func TestNewRegistersEveryProviderInPlanOrder(t *testing.T) {
	registry := New(Config{})
	want := []string{"openalex", "crossref", "semanticscholar", "arxiv", "pubmed"}
	got := registry.Keys()
	if len(got) != len(want) {
		t.Fatalf("providers = %v", got)
	}
	for index := range want {
		if got[index] != want[index] {
			t.Fatalf("providers = %v, want %v", got, want)
		}
	}
	for _, descriptor := range registry.Descriptors() {
		if descriptor.Available {
			t.Fatalf("live access was enabled without configuration: %+v", descriptor)
		}
	}
}

func TestBudgetedClientsAreIsolatedFromEachOtherAndTheCaller(t *testing.T) {
	base := &http.Client{}
	first := budgeted(base, time.Second)
	second := budgeted(base, time.Second)
	if base.Transport != nil {
		t.Fatal("the caller's client was mutated")
	}
	if first == second || first.Transport == second.Transport {
		t.Fatal("providers share one request budget")
	}
}

func TestBudgetedKeepsCallerSettings(t *testing.T) {
	base := &http.Client{Timeout: 5 * time.Second}
	client := budgeted(base, time.Second)
	if client.Timeout != 5*time.Second {
		t.Fatalf("timeout = %v", client.Timeout)
	}
	if base.Transport != nil {
		t.Fatal("the caller's client was mutated")
	}
}
