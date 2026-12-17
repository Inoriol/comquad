package output

// Error codes for the JSON error envelope (D9). Use these constants instead
// of string literals so the vocabulary stays consistent.
const (
	CodeCommandFailed   = "COMMAND_FAILED"
	CodeInvalidArgument = "INVALID_ARGUMENT"
	CodeNotFound        = "NOT_FOUND"
	CodeNotSupported    = "NOT_SUPPORTED"
	CodeUnknown         = "UNKNOWN"
)

// CodedError is an error that carries a machine-readable code for the JSON
// error envelope. Returning it (instead of calling PrintError and returning
// nil) keeps a single printing site in main and yields a non-zero exit code.
type CodedError struct {
	Code    string
	Message string
}

func (e *CodedError) Error() string {
	return e.Message
}

// NewError builds a CodedError with the given code.
func NewError(code, message string) *CodedError {
	return &CodedError{Code: code, Message: message}
}

// ErrorForEnvelope returns the code and message for an error, applying the
// default COMMAND_FAILED code to plain errors.
func ErrorForEnvelope(err error) (string, string) {
	if ce, ok := err.(*CodedError); ok {
		return ce.Code, ce.Message
	}
	return CodeCommandFailed, err.Error()
}
