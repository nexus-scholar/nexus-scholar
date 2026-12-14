package ai

import (
	"math"
	"strings"
	"testing"
)

func validRequest() Request {
	return Request{
		System:   "You are a careful research assistant.",
		Messages: []Message{{Role: RoleUser, Content: "Summarize the finding."}},
	}
}

func TestRequestValidateBounds(t *testing.T) {
	temperature := 1.5
	tooHot := 2.5
	negative := -0.5
	nan := math.NaN()
	inf := math.Inf(1)
	tooMany := make([]Message, MaxMessages+1)
	for i := range tooMany {
		tooMany[i] = Message{Role: RoleUser, Content: "x"}
	}
	cases := []struct {
		name    string
		request Request
		invalid bool
	}{
		{"minimal", validRequest(), false},
		{"no messages", Request{}, true},
		{"too many messages", Request{Messages: tooMany}, true},
		{"unknown role", Request{Messages: []Message{{Role: "system", Content: "x"}}}, true},
		{"empty content", Request{Messages: []Message{{Role: RoleUser, Content: "  \n"}}}, true},
		{"invalid utf8", Request{Messages: []Message{{Role: RoleUser, Content: string([]byte{0xff})}}}, true},
		{"system too long", Request{System: strings.Repeat("s", MaxSystemRunes+1), Messages: []Message{{Role: RoleUser, Content: "x"}}}, true},
		{"message too long", Request{Messages: []Message{{Role: RoleUser, Content: strings.Repeat("m", MaxMessageRunes+1)}}}, true},
		{"request too long", Request{Messages: []Message{
			{Role: RoleUser, Content: strings.Repeat("a", MaxMessageRunes)},
			{Role: RoleUser, Content: strings.Repeat("b", MaxMessageRunes)},
			{Role: RoleUser, Content: strings.Repeat("c", MaxMessageRunes)},
			{Role: RoleUser, Content: strings.Repeat("d", MaxMessageRunes)},
			{Role: RoleUser, Content: strings.Repeat("e", 1)},
		}}, true},
		{"negative max tokens", Request{Messages: []Message{{Role: RoleUser, Content: "x"}}, MaxTokens: -1}, true},
		{"max tokens over limit", Request{Messages: []Message{{Role: RoleUser, Content: "x"}}, MaxTokens: MaxTokensLimit + 1}, true},
		{"temperature over limit", Request{Messages: []Message{{Role: RoleUser, Content: "x"}}, Temperature: &tooHot}, true},
		{"temperature negative", Request{Messages: []Message{{Role: RoleUser, Content: "x"}}, Temperature: &negative}, true},
		{"temperature nan", Request{Messages: []Message{{Role: RoleUser, Content: "x"}}, Temperature: &nan}, true},
		{"temperature inf", Request{Messages: []Message{{Role: RoleUser, Content: "x"}}, Temperature: &inf}, true},
		{"temperature valid", Request{Messages: []Message{{Role: RoleUser, Content: "x"}}, Temperature: &temperature}, false},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			err := testCase.request.Validate()
			if testCase.invalid {
				if err == nil || CodeOf(err) != CodeInvalidRequest {
					t.Fatalf("Validate() = %v, want invalid_request", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("Validate() = %v", err)
			}
		})
	}
}

func TestRequestMaxTokensDefault(t *testing.T) {
	request := validRequest()
	if got := request.maxTokens(); got != DefaultMaxTokens {
		t.Fatalf("maxTokens() = %d, want default %d", got, DefaultMaxTokens)
	}
	request.MaxTokens = 32
	if got := request.maxTokens(); got != 32 {
		t.Fatalf("maxTokens() = %d, want 32", got)
	}
}
