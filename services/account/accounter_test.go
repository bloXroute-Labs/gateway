package account

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNoOpServiceDeniesAuthorization(t *testing.T) {
	_, err := NewNoOpService().Authorize(context.Background(), "Y3VzdG9tZXI6Y3JlZGVudGlhbA==", true, "127.0.0.1")
	require.ErrorIs(t, err, ErrMethodNotAllowed)
}
