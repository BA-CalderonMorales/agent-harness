package conversation

import "testing"

func TestClassifyInput(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  Type
	}{
		{"simple greeting", "Hello!", TypeGreeting},
		{"named greeting", "hey there", TypeGreeting},
		{"capability question", "What can you do?", TypeQuestion},
		{"plain casual", "How are you?", TypeCasual},
		{"thanks with task", "Thanks, now run the tests", TypeTask},
		{"greeting with task", "Hello, please fix names.py", TypeTask},
		{"task phrased as question", "Can you explain this function?", TypeTask},
		{"empty input", "  ", TypeCasual},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ClassifyInput(tt.input); got != tt.want {
				t.Fatalf("ClassifyInput(%q) = %v, want %v", tt.input, got, tt.want)
			}
		})
	}
}
