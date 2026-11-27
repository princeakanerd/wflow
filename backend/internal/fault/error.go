// Package fault defines errors that can be reported to the API caller.
package fault

type Error struct {
	Status  int    `json:"-"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *Error) Error() string { return e.Message }

func New(status int, code, message string) error { return &Error{status, code, message} }
func Invalid(code, message string) error         { return New(422, code, message) }
func Conflict(code, message string) error        { return New(409, code, message) }
