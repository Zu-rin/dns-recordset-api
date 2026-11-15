#!/usr/bin/env python3
"""DNSaaS E2E test.

Creates a tenant, zone, and various record sets via the API,
then verifies DNS resolution through BIND9.

Usage:
    python3 e2e_test.py
"""

import json
import subprocess
import sys
import time

import urllib.request
import urllib.error

API = "http://localhost:8080/v1"

# Bootstrap: the first admin tenant needs a dummy X-Tenant-ID because
# no tenants exist yet.  After creating the admin we use its real ID.
BOOTSTRAP_TENANT_ID = "00000000-0000-0000-0000-000000000000"


def api(method: str, path: str, tenant_id: str, body: dict | None = None) -> dict | None:
    url = f"{API}{path}"
    data = json.dumps(body).encode() if body else None
    req = urllib.request.Request(
        url,
        data=data,
        method=method,
        headers={
            "Content-Type": "application/json",
            "X-Tenant-ID": tenant_id,
        },
    )
    try:
        with urllib.request.urlopen(req) as resp:
            if resp.status == 204:
                return None
            return json.loads(resp.read())
    except urllib.error.HTTPError as e:
        print(f"  ERROR {e.code}: {e.read().decode()}", file=sys.stderr)
        sys.exit(1)


def dig(name: str, rtype: str = "A", port: int = 1053) -> str:
    result = subprocess.run(
        ["dig", f"@localhost", "-p", str(port), name, rtype, "+short"],
        capture_output=True, text=True,
    )
    return result.stdout.strip()


def section(title: str):
    print(f"\n{'='*60}")
    print(f"  {title}")
    print(f"{'='*60}")


def main():
    # ── 1. Admin tenant ──
    section("1. Create admin tenant")
    admin = api("POST", "/admin/tenants", BOOTSTRAP_TENANT_ID, {
        "name": "admin",
        "description": "Super Admin",
        "is_admin": True,
    })
    admin_id = admin["id"]
    print(f"  Admin tenant: {admin_id}")

    # ── 2. User tenant ──
    section("2. Create user tenant")
    tenant = api("POST", "/admin/tenants", admin_id, {
        "name": "demo-user",
        "description": "Demo tenant",
    })
    tenant_id = tenant["id"]
    print(f"  User tenant:  {tenant_id}")

    # ── 3. Zone ──
    section("3. Create zone: example.com.")
    zone = api("POST", "/zones", tenant_id, {
        "name": "example.com.",
        "soa": {
            "primary_ns": "ns1.example.com.",
            "admin_email": "admin.example.com.",
            "refresh": 3600,
            "retry": 900,
            "expire": 604800,
            "minimum_ttl": 300,
        },
    })
    zone_id = zone["id"]
    print(f"  Zone ID:  {zone_id}")
    print(f"  Serial:   {zone['soa_serial']}")

    # ── 4. Records ──
    records = [
        ("NS records",   "@",   "NS",  3600, [
            {"value": "ns1.example.com."},
            {"value": "ns2.example.com."},
        ]),
        ("A record (www)", "www", "A", 300, [
            {"value": "192.0.2.1"},
        ]),
        ("A record (app)", "app", "A", 300, [
            {"value": "192.0.2.10"},
            {"value": "192.0.2.11"},
        ]),
        ("MX records",   "@",   "MX", 3600, [
            {"value": "mail1.example.com.", "priority": 10},
            {"value": "mail2.example.com.", "priority": 20},
        ]),
        ("TXT record",   "@",   "TXT", 300, [
            {"value": "v=spf1 include:example.com ~all"},
        ]),
    ]

    for label, name, rtype, ttl, recs in records:
        section(f"4. Create {label}")
        rs = api("POST", f"/zones/{zone_id}/recordsets", tenant_id, {
            "name": name,
            "type": rtype,
            "ttl": ttl,
            "records": recs,
        })
        print(f"  RecordSet ID: {rs['id']}  ({name} {rtype})")

    # ── 5. Wait for zone transfer ──
    section("5. Waiting for zone transfer to BIND9")
    for i in range(10):
        result = dig("www.example.com", "A")
        if result:
            print(f"  Zone transfer confirmed after {i + 1}s")
            break
        print(f"  Waiting... ({i + 1}s)")
        time.sleep(1)
    else:
        print("  WARNING: Zone transfer may not have completed yet.")
        print("  BIND9 might need manual rndc reload or AXFR retry.")

    # ── 6. Verify DNS resolution ──
    section("6. DNS resolution test (dig @localhost -p 1053)")

    tests = [
        ("www.example.com", "A"),
        ("app.example.com", "A"),
        ("example.com",     "MX"),
        ("example.com",     "TXT"),
        ("example.com",     "SOA"),
    ]

    all_ok = True
    for name, rtype in tests:
        result = dig(name, rtype)
        status = "OK" if result else "EMPTY"
        if not result:
            all_ok = False
        print(f"  {name:30s} {rtype:5s} -> {result or '(no response)'}")

    print()
    if all_ok:
        print("  All DNS queries returned results!")
    else:
        print("  Some queries returned empty. Zone transfer may still be in progress.")
        print("  Try again: dig @localhost -p 1053 www.example.com A")


if __name__ == "__main__":
    main()
