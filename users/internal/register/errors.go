package register

type AppError struct {
	StatusCode int
	IntOpCode  int
	Message    string
	Err        error
}

func (e *AppError) Error() string {
	if e == nil {
		return ""
	}
	if e.Err != nil {
		return e.Err.Error()
	}
	return e.Message
}

func (e *AppError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

func NewValidationError(message string) *AppError {
	return &AppError{StatusCode: 400, IntOpCode: 1002, Message: message}
}

func NewPayloadError(message string) *AppError {
	return &AppError{StatusCode: 422, IntOpCode: 1003, Message: message}
}

func NewDuplicateEmailError() *AppError {
	return &AppError{StatusCode: 409, IntOpCode: 1001, Message: "El email ya se encuentra registrado"}
}

func NewInternalError(message string, err error) *AppError {
	return &AppError{StatusCode: 500, IntOpCode: 1099, Message: message, Err: err}
}
