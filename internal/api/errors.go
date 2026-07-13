package api

import "fmt"

// APIError represents a non-successful Synology WebAPI response.
type APIError struct {
	API    string
	Method string
	Code   int
}

func (e *APIError) Error() string {
	if msg, ok := errorMessages[e.Code]; ok {
		return fmt.Sprintf("%s.%s failed: %s (code %d)", e.API, e.Method, msg, e.Code)
	}
	return fmt.Sprintf("%s.%s failed with code %d", e.API, e.Method, e.Code)
}

// IsAuthError reports whether the error indicates the session is missing or expired,
// which the client uses to decide whether a silent re-login is worth attempting.
func IsAuthError(err error) bool {
	if e, ok := err.(*APIError); ok {
		return e.Code == 105 || e.Code == 106 || e.Code == 107 || e.Code == 119
	}
	return false
}

// errorMessages maps Synology error codes to human-readable text. Codes below 200 are
// the common cross-API auth/session codes; the rest are Photos/FileStation specifics
// seen in the wild.
var errorMessages = map[int]string{
	100: "unknown error",
	101: "invalid parameter",
	102: "the requested API does not exist",
	103: "the requested method does not exist",
	104: "the requested version is not supported",
	105: "insufficient user privilege / not logged in",
	106: "session timeout",
	107: "session interrupted by duplicate login",
	119: "invalid or expired session token (SID)",
	400: "invalid account or password",
	401: "account disabled",
	402: "permission denied",
	403: "2-factor authentication code required",
	404: "invalid 2-factor authentication code",
	407: "IP blocked / max tries exceeded",
	800: "malformed folder path",
	803: "target folder does not exist",
}
