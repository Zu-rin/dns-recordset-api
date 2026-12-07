package dnsnotify

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/miekg/dns"
)

// DNSNotifier sends DNS NOTIFY messages to secondary servers.
type DNSNotifier struct {
	secondaryServers []string // IP:port of BIND9 slaves
	logger           *slog.Logger
}

func NewDNSNotifier(servers []string, logger *slog.Logger) *DNSNotifier {
	return &DNSNotifier{
		secondaryServers: servers,
		logger:           logger,
	}
}

func (n *DNSNotifier) NotifyZoneChanged(ctx context.Context, zoneName string, newSerial uint32) error {
	m := new(dns.Msg)
	m.SetNotify(zoneName)

	// Only the serial matters to the secondary, but the names must still be
	// valid or the message is rejected with FORMERR.
	soa := &dns.SOA{
		Hdr:    dns.RR_Header{Name: zoneName, Rrtype: dns.TypeSOA, Class: dns.ClassINET},
		Ns:     ".",
		Mbox:   ".",
		Serial: newSerial,
	}
	m.Answer = append(m.Answer, soa)

	c := new(dns.Client)
	c.Net = "udp"

	var lastErr error
	for _, server := range n.secondaryServers {
		n.logger.Info("sending DNS NOTIFY", "zone", zoneName, "server", server, "serial", newSerial)
		resp, _, err := c.ExchangeContext(ctx, m, server)
		if err == nil && resp.Rcode != dns.RcodeSuccess {
			err = fmt.Errorf("rcode %s", dns.RcodeToString[resp.Rcode])
		}
		if err != nil {
			lastErr = fmt.Errorf("NOTIFY to %s failed: %w", server, err)
			n.logger.Error("NOTIFY failed", "server", server, "error", err)
		}
	}
	return lastErr
}
