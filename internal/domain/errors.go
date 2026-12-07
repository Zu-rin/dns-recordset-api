package domain

import "errors"

var (
	ErrNotFound        = errors.New("resource not found")
	ErrConflict        = errors.New("resource already exists")
	ErrForbidden       = errors.New("access denied")
	ErrInvalidInput    = errors.New("invalid input")
	ErrVersionConflict = errors.New("version conflict, resource was modified")
	ErrZoneNotActive   = errors.New("zone is not in active state")
	ErrTenantHasZones  = errors.New("tenant still has zones")
)
