package domain

import "time"

type TenantID string

type Tenant struct {
	ID          TenantID
	Name        string
	Description string
	IsAdmin     bool
	CreatedAt   time.Time
	UpdatedAt   time.Time
}
