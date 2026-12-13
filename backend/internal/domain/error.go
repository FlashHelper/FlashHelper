package domain

type ErrorKind uint8

const (
	InvalidInput ErrorKind = iota + 1
	Unauthorized
	Forbidden
	NotFound
	Conflict
	RateLimited
)

// Error describes an expected business failure without depending on HTTP.
type Error struct {
	Kind    ErrorKind
	Code    string
	Message string
}

func (e *Error) Error() string { return e.Message }

const MaxID int64 = 9007199254740991
