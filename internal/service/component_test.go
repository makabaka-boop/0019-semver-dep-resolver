package service

import "testing"

func TestValidatePackageName(t *testing.T) {
	valid := []string{"a", "my-component", "my_component", "abc123", "a-b_c9"}
	invalid := []string{"", "UPPER", "My-Comp", "-leading", "trailing-", "a.b", "s p a c e", "中文"}
	for _, c := range valid {
		if !ValidatePackageName(c) {
			t.Errorf("ValidatePackageName(%q) = false, want true", c)
		}
	}
	for _, c := range invalid {
		if ValidatePackageName(c) {
			t.Errorf("ValidatePackageName(%q) = true, want false", c)
		}
	}
}
