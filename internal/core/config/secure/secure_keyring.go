package secure

import (
	"fmt"
)

// PromptNewPassword prompts for a new password with confirmation
func PromptNewPassword() (string, error) {
	for {
		password, err := PromptPassword("Create master password: ")
		if err != nil {
			return "", err
		}

		if len(password) < 8 {
			fmt.Println("Password must be at least 8 characters.")
			continue
		}

		confirm, err := PromptPassword("Confirm master password: ")
		if err != nil {
			return "", err
		}

		if password != confirm {
			fmt.Println("Passwords do not match.")
			continue
		}

		return password, nil
	}
}

// ClearSecureConfig removes all secure credentials

// isKeychainAvailable checks if macOS keychain is available
func isKeychainAvailable() bool {
	// For now, return false as we haven't implemented keychain integration
	// This would require cgo or external commands
	return false
}
