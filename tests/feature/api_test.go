package feature_test

import (
	"testing"

	laravel "go.laravel.com"

	"app/internal/version"
	"app/tests"
)

func TestTheAPIReportsVersions(t *testing.T) {
	client := tests.New(t)

	client.GetJSON("/api/version").AssertOK().AssertJSON(map[string]string{
		"app":     version.Version,
		"commit":  version.Commit,
		"laravel": laravel.Version,
	})
}
