package ai

import (
	"errors"
	"net/http"
)

// IsGatewayFallbackError reports whether err is a transport-level failure or a
// 404 from the MLflow gateway, i.e. whether falling back to a direct provider
// is appropriate.
func IsGatewayFallbackError(err error) bool {
	var connErr *ConnectivityError
	if errors.As(err, &connErr) {
		return true
	}
	var statusErr *HTTPStatusError
	return errors.As(err, &statusErr) && statusErr.StatusCode == http.StatusNotFound
}
