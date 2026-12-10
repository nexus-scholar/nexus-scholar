package researchworkspaces

import "testing"

func TestAuditQuery(t *testing.T) {
	tests := []struct {
		query string
		after int64
		limit int
		valid bool
	}{
		{"", 0, 50, true},
		{"after=9223372036854775807&limit=100", 9223372036854775807, 100, true},
		{"after=0&limit=1", 0, 1, true},
		{"after=-1", 0, 0, false},
		{"after=9223372036854775808", 0, 0, false},
		{"after=1&after=2", 0, 0, false},
		{"limit=0", 0, 0, false},
		{"limit=101", 0, 0, false},
		{"limit=", 0, 0, false},
		{"limit=+1", 0, 0, false},
		{"unknown=1", 0, 0, false},
		{"after=%zz", 0, 0, false},
	}
	for _, tt := range tests {
		after, limit, err := auditQuery(tt.query)
		if (err == nil) != tt.valid || (tt.valid && (after != tt.after || limit != tt.limit)) {
			t.Errorf("auditQuery(%q) = %d, %d, %v", tt.query, after, limit, err)
		}
	}
}
