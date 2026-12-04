package repository

type ErrNotFound struct {
	what string
	code string
}

func (e ErrNotFound) Error() string { return e.what + " not found" }
func (e ErrNotFound) Code() string  { return e.code }

type ErrConflict struct {
	what string
	code string
}

func (e ErrConflict) Error() string { return e.what }
func (e ErrConflict) Code() string  { return e.code }
