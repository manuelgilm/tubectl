package ai

import (
	"errors"
	"testing"
)

func TestIsGatewayFallbackError(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{"nil", nil, false},
		{"connectivity", &ConnectivityError{Err: errors.New("boom")}, true},
		{"not found", &HTTPStatusError{StatusCode: 404}, true},
		{"server error", &HTTPStatusError{StatusCode: 500}, false},
		{"unauthorized", &HTTPStatusError{StatusCode: 401}, false},
		{"other", errors.New("other"), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsGatewayFallbackError(tt.err); got != tt.want {
				t.Errorf("IsGatewayFallbackError(%v) = %v, want %v", tt.err, got, tt.want)
			}
		})
	}
}
