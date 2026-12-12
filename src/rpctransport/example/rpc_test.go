package example

import (
	"strings"
	"testing"
)

func TestValidateServiceName(t *testing.T) {
	for name, ok := range map[string]bool{
		"billing":               true,
		"":                      false,
		"two words":             false,
		strings.Repeat("a", 63): true,
		strings.Repeat("a", 64): false,
		"api-gateway":           true,
	} {
		if err := validateServiceName(name); (err == nil) != ok {
			t.Errorf("validateServiceName(%.20q) = %v, want ok=%v", name, err, ok)
		}
	}
}
