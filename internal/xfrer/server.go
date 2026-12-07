package xfrer

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"strings"

	"github.com/miekg/dns"

	"github.com/Zu-rin/dns-recordset-api/internal/domain"
	"github.com/Zu-rin/dns-recordset-api/internal/port/repository"
)

// XFRServer is the hidden primary. It answers only what secondaries need:
// SOA queries (UDP/TCP) to check the serial, and AXFR (TCP) to transfer the zone.
// It serves the active zones and the catalog zone that lists them.
type XFRServer struct {
	zoneRepo       repository.ZoneRepository
	catalogRepo    repository.CatalogRepository
	catalogZone    string
	servers        []*dns.Server
	allowedClients map[string]bool
	logger         *slog.Logger
}

type Config struct {
	ListenAddr     string
	AllowedClients []string
	// CatalogZone must be a lowercase FQDN.
	CatalogZone string
}

func NewXFRServer(zoneRepo repository.ZoneRepository, catalogRepo repository.CatalogRepository, cfg *Config, logger *slog.Logger) *XFRServer {
	s := &XFRServer{
		zoneRepo:       zoneRepo,
		catalogRepo:    catalogRepo,
		catalogZone:    cfg.CatalogZone,
		allowedClients: make(map[string]bool),
		logger:         logger,
	}

	for _, c := range cfg.AllowedClients {
		if c != "" {
			s.allowedClients[c] = true
		}
	}

	mux := dns.NewServeMux()
	mux.HandleFunc(".", s.handleDNS)

	for _, network := range []string{"udp", "tcp"} {
		s.servers = append(s.servers, &dns.Server{Addr: cfg.ListenAddr, Net: network, Handler: mux})
	}
	return s
}

// ListenAndServe serves UDP and TCP, and returns when either listener stops.
func (s *XFRServer) ListenAndServe() error {
	s.logger.Info("XFRer starting", "addr", s.servers[0].Addr)
	errCh := make(chan error, len(s.servers))
	for _, srv := range s.servers {
		go func() { errCh <- srv.ListenAndServe() }()
	}
	return <-errCh
}

func (s *XFRServer) Shutdown() error {
	var errs []error
	for _, srv := range s.servers {
		errs = append(errs, srv.Shutdown())
	}
	return errors.Join(errs...)
}

func (s *XFRServer) handleDNS(w dns.ResponseWriter, r *dns.Msg) {
	if r.Opcode != dns.OpcodeQuery {
		reply(w, r, dns.RcodeNotImplemented)
		return
	}
	if len(r.Question) != 1 {
		reply(w, r, dns.RcodeFormatError)
		return
	}

	remoteIP, _, _ := net.SplitHostPort(w.RemoteAddr().String())
	if len(s.allowedClients) > 0 && !s.allowedClients[remoteIP] {
		s.logger.Warn("query denied", "client", remoteIP, "name", r.Question[0].Name)
		reply(w, r, dns.RcodeRefused)
		return
	}

	q := r.Question[0]
	zoneName := strings.ToLower(q.Name)
	switch q.Qtype {
	case dns.TypeSOA:
		s.serveSOA(w, r, zoneName)
	case dns.TypeAXFR:
		if _, isTCP := w.RemoteAddr().(*net.TCPAddr); !isTCP {
			reply(w, r, dns.RcodeRefused)
			return
		}
		s.serveAXFR(w, r, zoneName, remoteIP)
	default:
		reply(w, r, dns.RcodeRefused)
	}
}

func (s *XFRServer) serveSOA(w dns.ResponseWriter, r *dns.Msg, zoneName string) {
	ctx := context.Background()
	soa, err := s.loadSOA(ctx, zoneName)
	if err != nil {
		s.replyLookupError(w, r, zoneName, err)
		return
	}

	m := new(dns.Msg)
	m.SetReply(r)
	m.Authoritative = true
	m.Answer = []dns.RR{soa}
	_ = w.WriteMsg(m)
}

func (s *XFRServer) serveAXFR(w dns.ResponseWriter, r *dns.Msg, zoneName, client string) {
	ctx := context.Background()
	rrs, err := s.loadZoneRRs(ctx, zoneName)
	if err != nil {
		s.replyLookupError(w, r, zoneName, err)
		return
	}
	s.logger.Info("AXFR", "zone", zoneName, "serial", rrs[0].(*dns.SOA).Serial, "client", client)

	chunks := chunkRRs(rrs, axfrMessageBytes)
	ch := make(chan *dns.Envelope, len(chunks))
	for _, rrs := range chunks {
		ch <- &dns.Envelope{RR: rrs}
	}
	close(ch)

	if err := new(dns.Transfer).Out(w, r, ch); err != nil {
		s.logger.Error("AXFR transfer failed", "zone", zoneName, "error", err)
	}
}

func (s *XFRServer) loadSOA(ctx context.Context, zoneName string) (*dns.SOA, error) {
	if zoneName == s.catalogZone {
		serial, err := s.catalogRepo.GetSerial(ctx)
		if err != nil {
			return nil, err
		}
		return catalogSOA(zoneName, serial), nil
	}
	zone, _, err := s.zoneRepo.GetForTransfer(ctx, zoneName)
	if err != nil {
		return nil, err
	}
	return soaRR(zone), nil
}

// loadZoneRRs returns the AXFR answer, which starts and ends with the SOA.
func (s *XFRServer) loadZoneRRs(ctx context.Context, zoneName string) ([]dns.RR, error) {
	if zoneName == s.catalogZone {
		serial, members, err := s.catalogRepo.GetForTransfer(ctx)
		if err != nil {
			return nil, err
		}
		return buildCatalogRRs(zoneName, serial, members), nil
	}
	zone, recordSets, err := s.zoneRepo.GetForTransfer(ctx, zoneName)
	if err != nil {
		return nil, err
	}
	return s.buildZoneRRs(ctx, zone, recordSets), nil
}

func (s *XFRServer) replyLookupError(w dns.ResponseWriter, r *dns.Msg, zoneName string, err error) {
	if errors.Is(err, domain.ErrNotFound) {
		reply(w, r, dns.RcodeNotAuth)
		return
	}
	s.logger.Error("failed to load zone", "zone", zoneName, "error", err)
	reply(w, r, dns.RcodeServerFailure)
}

// axfrMessageBytes keeps each AXFR message well below the 64 KiB DNS message
// limit, since dns.Transfer sends every envelope as one message.
const axfrMessageBytes = 16 * 1024

func chunkRRs(rrs []dns.RR, maxBytes int) [][]dns.RR {
	var chunks [][]dns.RR
	var cur []dns.RR
	size := 0
	for _, rr := range rrs {
		n := dns.Len(rr)
		if len(cur) > 0 && size+n > maxBytes {
			chunks = append(chunks, cur)
			cur, size = nil, 0
		}
		cur = append(cur, rr)
		size += n
	}
	if len(cur) > 0 {
		chunks = append(chunks, cur)
	}
	return chunks
}

func reply(w dns.ResponseWriter, r *dns.Msg, rcode int) {
	m := new(dns.Msg)
	m.SetRcode(r, rcode)
	_ = w.WriteMsg(m)
}
