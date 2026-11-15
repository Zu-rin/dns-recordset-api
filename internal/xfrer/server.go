package xfrer

import (
	"log/slog"
	"net"

	"github.com/miekg/dns"

	"github.com/Zu-rin/dns-recordset-api/internal/port/repository"
)

type XFRServer struct {
	zoneRepo       repository.ZoneRepository
	server         *dns.Server
	allowedClients map[string]bool
	logger         *slog.Logger
}

type Config struct {
	ListenAddr     string
	AllowedClients []string
}

func NewXFRServer(zoneRepo repository.ZoneRepository, cfg *Config, logger *slog.Logger) *XFRServer {
	s := &XFRServer{
		zoneRepo:       zoneRepo,
		allowedClients: make(map[string]bool),
		logger:         logger,
	}

	for _, c := range cfg.AllowedClients {
		s.allowedClients[c] = true
	}

	mux := dns.NewServeMux()
	mux.HandleFunc(".", s.handleDNS)

	s.server = &dns.Server{
		Addr:    cfg.ListenAddr,
		Net:     "tcp",
		Handler: mux,
	}

	return s
}

func (s *XFRServer) ListenAndServe() error {
	s.logger.Info("XFRer starting", "addr", s.server.Addr)
	return s.server.ListenAndServe()
}

func (s *XFRServer) Shutdown() error {
	return s.server.Shutdown()
}

func (s *XFRServer) handleDNS(w dns.ResponseWriter, r *dns.Msg) {
	if len(r.Question) == 0 {
		dns.HandleFailed(w, r)
		return
	}

	q := r.Question[0]

	if q.Qtype != dns.TypeAXFR {
		m := new(dns.Msg)
		m.SetRcode(r, dns.RcodeRefused)
		w.WriteMsg(m)
		return
	}

	// ACL check
	if len(s.allowedClients) > 0 {
		remoteIP, _, _ := net.SplitHostPort(w.RemoteAddr().String())
		if !s.allowedClients[remoteIP] {
			s.logger.Warn("AXFR denied", "client", remoteIP, "zone", q.Name)
			m := new(dns.Msg)
			m.SetRcode(r, dns.RcodeRefused)
			w.WriteMsg(m)
			return
		}
	}

	zoneName := q.Name
	s.logger.Info("AXFR request", "zone", zoneName, "client", w.RemoteAddr().String())

	rrs, err := s.buildZoneRRs(zoneName)
	if err != nil {
		s.logger.Error("failed to build zone", "zone", zoneName, "error", err)
		dns.HandleFailed(w, r)
		return
	}

	ch := make(chan *dns.Envelope, 2)
	tr := new(dns.Transfer)

	go func() {
		ch <- &dns.Envelope{RR: rrs}
		close(ch)
	}()

	if err := tr.Out(w, r, ch); err != nil {
		s.logger.Error("AXFR transfer failed", "zone", zoneName, "error", err)
	}
}
