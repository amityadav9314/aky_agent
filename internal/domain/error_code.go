package domain

type ErrorCode string

const (
	ErrUnknown                       ErrorCode = "ERR_0000"
	ErrInternal                      ErrorCode = "ERR_1001"
	ErrInvalidId                     ErrorCode = "ERR_1002"
	ErrMarshal                       ErrorCode = "ERR_1003"
	ErrLLM                           ErrorCode = "ERR_1004"
	ErrGRPCFailed                    ErrorCode = "ERR_1005"
	ErrStreamFailedWithoutStopReason ErrorCode = "ERR_1006"
)

type Origin string

const (
	EXT Origin = "EXT"
	INT Origin = "INT"
)

type Error struct {
	HttpStatus  int       `json:"httpStatus"`
	ErrorCode   ErrorCode `json:"errorCode"`
	Description string    `json:"description"`
	Origin      Origin    `json:"origin"`
}
