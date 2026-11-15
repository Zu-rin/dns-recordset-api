package notifier

import "context"

// Notifier sends DNS NOTIFY messages to secondary DNS servers.
type Notifier interface {
	NotifyZoneChanged(ctx context.Context, zoneName string, newSerial uint32) error
}
