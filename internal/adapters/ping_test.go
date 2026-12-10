package adapters

import (
	"errors"
	"testing"
	"time"

	"github.com/shreyas-jadhav/ai-quota-tracker/internal/core"
)

func TestClassifyPingOutput(t *testing.T) {
	tests := []struct {
		name        string
		output      string
		err         error
		status      core.Status
		modelExists bool
	}{
		{"success", "OK", nil, core.StatusAvailable, true},
		{"unsupported model", "ERROR: model is not supported", errors.New("exit status 1"), core.StatusExhausted, false},
		{"login required", "Please log in", errors.New("exit status 1"), core.StatusNotLoggedIn, true},
		{"quota reached", "429 rate limit reached", errors.New("exit status 1"), core.StatusExhausted, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := classifyPingOutput("codex", "model-x", tt.output, tt.err, 42, time.Hour)
			if got.Status != tt.status || got.ModelExists != tt.modelExists {
				t.Fatalf("got status=%s modelExists=%v; want status=%s modelExists=%v", got.Status, got.ModelExists, tt.status, tt.modelExists)
			}
			if got.LatencyMS != 42 || got.Note == "" {
				t.Fatalf("incomplete ping result: %+v", got)
			}
		})
	}
}
