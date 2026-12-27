package conversation

import (
	"regexp"
	"strings"
)

// Type categorizes user input.
type Type int

const (
	// TypeGreeting is a simple hello/greeting.
	TypeGreeting Type = iota
	// TypeQuestion is a question about the agent/capabilities.
	TypeQuestion
	// TypeCasual is casual conversation.
	TypeCasual
	// TypeTask is a work-related request (should use tools).
	TypeTask
)

// greetingPatterns matches common greeting phrases.
var greetingPatterns = []*regexp.Regexp{
	regexp.MustCompile(`^(?i)(hi|hello|hey|howdy|greetings|what's up|sup)[\s!]*$`),
	regexp.MustCompile(`^(?i)(hi|hello|hey)[\s]+(there|harness|agent|assistant)[\s!]*$`),
	regexp.MustCompile(`^(?i)(good\s+(morning|afternoon|evening|day))[\s!]*$`),
	regexp.MustCompile(`^(?i)(yo|hiya|howdy)[\s!]*$`),
}

// questionPatterns matches questions about the agent.
var questionPatterns = []*regexp.Regexp{
	regexp.MustCompile(`^(?i)(what can you do|who are you|what are you|how do you work|what can you help with)[?\s]*$`),
	regexp.MustCompile(`^(?i)(help|commands|capabilities)[?\s]*$`),
	regexp.MustCompile(`(?i)^(what do you do|what are your capabilities|how can you help)`),
}

// casualPatterns matches casual conversation.
var casualPatterns = []*regexp.Regexp{
	regexp.MustCompile(`^(?i)(how are you|how's it going|what's up|how do you feel)[?\s]*$`),
	regexp.MustCompile(`(?i)(thank you|thanks|great|awesome|cool|nice|good job)`),
	regexp.MustCompile(`(?i)(tell me a joke|say something|talk to me)`),
}

// taskIndicators suggests the user wants to do actual work.
var taskIndicators = []*regexp.Regexp{
	regexp.MustCompile(`(?i)(create|write|edit|modify|fix|debug|build|run|test|refactor|implement|add|remove|delete|find|search|look up|check|analyze|review|explain|help me with|can you)`),
	regexp.MustCompile(`[@\./]`), // File references, @mentions
	regexp.MustCompile(`(?i)(file|folder|directory|repo|repository|code|function|class|method|variable)`),
}

// ClassifyInput determines the type of conversation from user input.
func ClassifyInput(input string) Type {
	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		return TypeCasual
	}

	// Check for greetings first
	for _, pattern := range greetingPatterns {
		if pattern.MatchString(trimmed) {
			return TypeGreeting
		}
	}

	// Check for questions about capabilities
	for _, pattern := range questionPatterns {
		if pattern.MatchString(trimmed) {
			return TypeQuestion
		}
	}

	// Check for task indicators FIRST
	for _, pattern := range taskIndicators {
		if pattern.MatchString(trimmed) {
			return TypeTask
		}
	}

	// Check for casual conversation
	for _, pattern := range casualPatterns {
		if pattern.MatchString(trimmed) {
			return TypeCasual
		}
	}

	// Default to task for anything else
	return TypeTask
}
