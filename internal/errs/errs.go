package errs

import (
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// apiError is the standard error of this API which represents the sanitized error received by the frontend
// and the internal error to be logged on the backend system.
type apiError struct {
	code      codes.Code
	internal  error
	sanitized error
}

type opt func(*apiError)

// WithInternalError overwrites the default APIError internal error
func WithInternalError(err error) opt {
	return func(a *apiError) {
		a.internal = err
	}
}

// New constructs an APIError where the error passed is used both as the sanitized version and the internal version.
// If the caller passes the WithInternalError option, the internal error will be overwritten with the callers desired error.
func New(code codes.Code, err error, opts ...opt) error {
	apiError := &apiError{
		code:      code,
		internal:  err,
		sanitized: err,
	}

	for _, opt := range opts {
		opt(apiError)
	}

	return apiError
}

// Error satisfies the go standard error interface
func (a apiError) Error() string {
	return status.Error(a.code, a.internal.Error()).Error()
}

// Sanitize sanitizes the APIError into a safe message from a frontend consumer
func Sanitize(err error) error {
	if a, ok := err.(*apiError); ok {
		return status.Error(a.code, a.sanitized.Error())
	}
	return status.Error(codes.Internal, "internal server error")
}
