package repository

import "context"

// TransactionManager abstracts database transactions across different DB backends.
type TransactionManager interface {
	WithTransaction(ctx context.Context, fn func(ctx context.Context) error) error
}
