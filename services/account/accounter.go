package account

import (
	"context"
	"errors"

	sdnmessage "github.com/bloXroute-Labs/bxcommon-go/v2/sdnsdk/message"
)

// ErrMethodNotAllowed is returned when the account is not authorized to call a method.
var ErrMethodNotAllowed = errors.New("not authorized to call this method")

// Accounter authorizes credentials from an encoded authorization header.
type Accounter interface {
	Authorize(ctx context.Context, authHeader string, allowAccessByOtherAccounts bool, remoteAddr string) (sdnmessage.Account, error)
}

type noOpService struct{}

// NewNoOpService returns an account service that denies all authorization requests.
func NewNoOpService() Accounter {
	return noOpService{}
}

func (noOpService) Authorize(context.Context, string, bool, string) (sdnmessage.Account, error) {
	return sdnmessage.Account{}, ErrMethodNotAllowed
}
