package step

import (
	"testing"
)

func TestSanitizeFilename(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"Test and Build", "Test-and-Build"},
		{"Deploy to Production", "Deploy-to-Production"},
		{"step/with/slashes", "step_with_slashes"},
		{"step:with:colons", "step_with_colons"},
		{"normal-name", "normal-name"},
		{"has spaces and/slash", "has-spaces-and_slash"},
		{"pipe|char", "pipe_char"},
		{"question?mark", "question_mark"},
		{"star*glob", "star_glob"},
		{"{cec5beef-dead-deed-bead-5ae1bedd9ada}", "{cec5beef-dead-deed-bead-5ae1bedd9ada}"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := sanitizeFilename(tt.input)
			if got != tt.expected {
				t.Errorf("sanitizeFilename(%q) = %q, want %q", tt.input, got, tt.expected)
			}
		})
	}
}

func TestResolveStepUUID_PassthroughUUID(t *testing.T) {
	// When given a valid UUID (with braces, like Bitbucket returns),
	// resolveStepUUID should return it unchanged without making API calls.
	// We can't test the API-calling path without a live profile, but we can
	// verify the UUID passthrough path works.

	testUUIDs := []string{
		"{cec5beef-dead-deed-bead-5ae1bedd9ada}",
		"cec5beef-dead-deed-bead-5ae1bedd9ada",
	}

	for _, uuid := range testUUIDs {
		t.Run(uuid, func(t *testing.T) {
			// resolveStepUUID requires a cobra.Command, but for the UUID
			// passthrough path it returns before using cmd, so we pass nil
			// and verify it doesn't panic.
			// Note: This works because ParseUUID succeeds and returns early.
			got, err := resolveStepUUID(nil, "123", uuid)
			if err != nil {
				t.Errorf("resolveStepUUID(nil, %q, %q) returned error: %v", "123", uuid, err)
			}
			if got != uuid {
				t.Errorf("resolveStepUUID(nil, %q, %q) = %q, want %q", "123", uuid, got, uuid)
			}
		})
	}
}
