package dnsrr

import (
	"errors"
	"testing"

	"github.com/Zu-rin/dns-recordset-api/internal/domain"
)

const zone = "example.com."

func recordSet(name string, t domain.RRType, values ...string) *domain.RecordSet {
	rs := &domain.RecordSet{Name: name, Type: t, TTL: 300}
	for _, v := range values {
		rs.Records = append(rs.Records, domain.Record{Value: v})
	}
	return rs
}

func TestNormalize(t *testing.T) {
	tests := []struct {
		name string
		rs   *domain.RecordSet
		want []string
	}{
		{"A", recordSet("www", domain.RRTypeA, "192.0.2.1"), []string{"192.0.2.1"}},
		{"AAAA", recordSet("www", domain.RRTypeAAAA, "2001:db8::1"), []string{"2001:db8::1"}},
		{"MX relative target", recordSet("@", domain.RRTypeMX, "10 mail"), []string{"10 mail.example.com."}},
		{"SRV", recordSet("_sip._tcp", domain.RRTypeSRV, "10 60 5060 sip.example.com."), []string{"10 60 5060 sip.example.com."}},
		{"CAA", recordSet("@", domain.RRTypeCAA, `0 issue "letsencrypt.org"`), []string{`0 issue "letsencrypt.org"`}},
		{"TXT", recordSet("@", domain.RRTypeTXT, `"v=spf1 -all"`), []string{`"v=spf1 -all"`}},
		{"CNAME", recordSet("app", domain.RRTypeCNAME, "www"), []string{"www.example.com."}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := Normalize(zone, tt.rs); err != nil {
				t.Fatalf("Normalize() error = %v", err)
			}
			for i, want := range tt.want {
				if got := tt.rs.Records[i].Value; got != want {
					t.Errorf("value[%d] = %q, want %q", i, got, want)
				}
			}
		})
	}
}

func TestNormalizeRejects(t *testing.T) {
	tests := []struct {
		name string
		rs   *domain.RecordSet
	}{
		{"invalid IPv4", recordSet("www", domain.RRTypeA, "999.0.0.1")},
		{"IPv6 in A", recordSet("www", domain.RRTypeA, "2001:db8::1")},
		{"MX without preference", recordSet("@", domain.RRTypeMX, "mail.example.com.")},
		{"SRV without port", recordSet("_sip._tcp", domain.RRTypeSRV, "10 sip.example.com.")},
		{"line break", recordSet("www", domain.RRTypeA, "192.0.2.1\nevil 300 IN A 192.0.2.2")},
		{"empty value", recordSet("www", domain.RRTypeA, " ")},
		{"no records", recordSet("www", domain.RRTypeA)},
		{"duplicate", recordSet("www", domain.RRTypeA, "192.0.2.1", "192.0.2.1")},
		{"multiple CNAME", recordSet("app", domain.RRTypeCNAME, "a.example.com.", "b.example.com.")},
		{"CNAME at apex", recordSet("@", domain.RRTypeCNAME, "www.example.com.")},
		{"absolute name", recordSet("www.example.com.", domain.RRTypeA, "192.0.2.1")},
		{"unsupported type", recordSet("www", "SOA", "ns. admin. 1 2 3 4 5")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := Normalize(zone, tt.rs)
			if !errors.Is(err, domain.ErrInvalidInput) {
				t.Fatalf("Normalize() error = %v, want ErrInvalidInput", err)
			}
		})
	}
}

func TestBuildOwnerName(t *testing.T) {
	rrs, err := Build(zone, recordSet("@", domain.RRTypeA, "192.0.2.1"))
	if err != nil {
		t.Fatal(err)
	}
	if got := rrs[0].Header().Name; got != zone {
		t.Errorf("apex owner = %q, want %q", got, zone)
	}

	rrs, err = Build(zone, recordSet("WWW", domain.RRTypeA, "192.0.2.1"))
	if err != nil {
		t.Fatal(err)
	}
	if got := rrs[0].Header().Name; got != "www.example.com." {
		t.Errorf("owner = %q, want www.example.com.", got)
	}
}

func TestNormalizeZoneName(t *testing.T) {
	got, err := NormalizeZoneName("Example.COM")
	if err != nil || got != "example.com." {
		t.Errorf("NormalizeZoneName() = %q, %v", got, err)
	}
	if _, err := NormalizeZoneName("."); !errors.Is(err, domain.ErrInvalidInput) {
		t.Errorf("root zone should be rejected, got %v", err)
	}
}

func TestIsWithin(t *testing.T) {
	cases := []struct {
		parent, name string
		want         bool
	}{
		{"catalog.dnsaas.internal.", "catalog.dnsaas.internal.", true},
		{"catalog.dnsaas.internal.", "a.zones.catalog.dnsaas.internal.", true},
		{"catalog.dnsaas.internal.", "dnsaas.internal.", false},
		{"catalog.dnsaas.internal.", "xcatalog.dnsaas.internal.", false},
	}
	for _, c := range cases {
		if got := IsWithin(c.parent, c.name); got != c.want {
			t.Errorf("IsWithin(%s, %s) = %v, want %v", c.parent, c.name, got, c.want)
		}
	}
}
