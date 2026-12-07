#!/usr/bin/env python3
"""DNSaaS E2E test.

Drives the API and checks every change through BIND9 with dig:
record set create/update/delete, optimistic locking, input validation,
and zone delete/re-create. Each change must reach BIND9 within a few
seconds, which only happens via DNS NOTIFY (SOA refresh is much longer).

Usage:
    python3 e2e_test.py
"""

from __future__ import annotations

import json
import os
import subprocess
import sys
import time
import urllib.error
import urllib.request

API = "http://localhost:8080/v1"
COMPOSE_FILE = os.path.join(os.path.dirname(os.path.abspath(__file__)), "docker-compose.yaml")
ZONE = "example.com."
CATALOG = "catalog.dnsaas.internal."
PROPAGATION_TIMEOUT = 10

# Admin tenant registered by the API on startup from playground/api-config.yaml
ADMIN_TENANT_ID = "00000000-0000-7000-8000-000000000001"


class TestFailure(Exception):
    pass


def api(method: str, path: str, tenant_id: str, body: dict | None = None, expect: int | None = None) -> dict | None:
    req = urllib.request.Request(
        f"{API}{path}",
        data=json.dumps(body).encode() if body is not None else None,
        method=method,
        headers={"Content-Type": "application/json", "X-Tenant-ID": tenant_id},
    )
    try:
        with urllib.request.urlopen(req) as resp:
            status, raw = resp.status, resp.read()
    except urllib.error.HTTPError as e:
        status, raw = e.code, e.read()

    ok = status == expect if expect is not None else 200 <= status < 300
    if not ok:
        raise TestFailure(f"{method} {path}: got {status}, want {expect or '2xx'}: {raw.decode()}")
    return json.loads(raw) if raw else None


def dig(name: str, rtype: str) -> list[str]:
    # TCP, because Docker Desktop may not forward UDP to the published port.
    result = subprocess.run(
        ["dig", "@127.0.0.1", "-p", "1053", "+tcp", "+short", "+time=2", "+tries=1", name, rtype],
        capture_output=True, text=True,
    )
    lines = [l for l in result.stdout.splitlines() if l]
    if result.returncode != 0 or any(l.startswith(";") for l in lines):
        raise TestFailure(f"dig {name} {rtype} failed: {result.stdout.strip()}")
    return sorted(lines)


def wait_for(name: str, rtype: str, want: list[str]):
    want = sorted(want)
    deadline = time.time() + PROPAGATION_TIMEOUT
    while True:
        got = dig(name, rtype)
        if got == want:
            print(f"  OK  {name:28s} {rtype:5s} -> {', '.join(got) or '(none)'}")
            return
        if time.time() > deadline:
            raise TestFailure(f"{name} {rtype}: got {got}, want {want}")
        time.sleep(0.5)


def dig_status(name: str, rtype: str) -> str:
    result = subprocess.run(
        ["dig", "@127.0.0.1", "-p", "1053", "+tcp", "+time=2", "+tries=1", name, rtype],
        capture_output=True, text=True,
    )
    for line in result.stdout.splitlines():
        if "status:" in line:
            return line.split("status:")[1].split(",")[0].strip()
    raise TestFailure(f"dig {name} {rtype}: no status in output: {result.stdout.strip()}")


def wait_for_status(name: str, rtype: str, want: str):
    deadline = time.time() + PROPAGATION_TIMEOUT
    while True:
        got = dig_status(name, rtype)
        if got == want:
            print(f"  OK  {name:28s} {rtype:5s} -> {got}")
            return
        if time.time() > deadline:
            raise TestFailure(f"{name} {rtype}: status {got}, want {want}")
        time.sleep(0.5)


def catalog_member(zone_id: str) -> str:
    return f"{zone_id}.zones.{CATALOG}"


def wait_for_serial(serial: int):
    deadline = time.time() + PROPAGATION_TIMEOUT
    while True:
        soa = dig(ZONE, "SOA")
        current = int(soa[0].split()[2]) if soa else 0
        if current >= serial:
            print(f"  OK  BIND9 serial {current} (>= {serial})")
            return
        if time.time() > deadline:
            raise TestFailure(f"BIND9 serial is {current}, want >= {serial}")
        time.sleep(0.5)


def section(title: str):
    print(f"\n== {title}")


def get_zone(tenant_id: str, zone_id: str) -> dict:
    return api("GET", f"/zones/{zone_id}", tenant_id)


def main():
    section("Admin tenant from config file")
    admin = api("GET", f"/admin/tenants/{ADMIN_TENANT_ID}", ADMIN_TENANT_ID)
    if not admin["is_admin"]:
        raise TestFailure(f"admin tenant is not admin: {admin}")

    section("Create tenant and zone")
    tenant_name = f"demo-{time.time_ns()}"
    tenant_id = api("POST", "/admin/tenants", ADMIN_TENANT_ID, {
        "name": tenant_name, "description": "E2E tenant",
    })["id"]
    zone = api("POST", "/zones", tenant_id, {
        "name": ZONE,
        "soa": {"primary_ns": "ns1.example.com.", "admin_email": "admin.example.com."},
    })
    zone_id = zone["id"]
    print(f"  zone {zone_id} serial {zone['soa_serial']}")

    section("Zone is added to BIND9 through the catalog zone")
    wait_for(catalog_member(zone_id), "PTR", [ZONE])
    wait_for_serial(zone["soa_serial"])
    api("POST", "/zones", tenant_id, {"name": f"zones.{CATALOG}"}, expect=400)
    print("  OK  catalog zone name is reserved (400)")

    section("Create record sets")
    record_sets = {}
    for name, rtype, values in [
        ("@", "NS", ["ns1.example.com.", "ns2"]),
        ("www", "A", ["192.0.2.1"]),
        ("app", "CNAME", ["www"]),
        ("@", "MX", ["10 mail1", "20 mail2.example.com."]),
        ("@", "TXT", ['"v=spf1 include:example.com ~all"']),
        ("_sip._tcp", "SRV", ["10 60 5060 sip.example.com."]),
        ("@", "CAA", ['0 issue "letsencrypt.org"']),
    ]:
        rs = api("POST", f"/zones/{zone_id}/recordsets", tenant_id, {
            "name": name, "type": rtype, "ttl": 300, "records": [{"value": v} for v in values],
        })
        record_sets[(name, rtype)] = rs
        print(f"  {name:10s} {rtype:5s} -> {[r['value'] for r in rs['records']]}")

    section("List record sets")
    listed = api("GET", f"/zones/{zone_id}/recordsets", tenant_id)
    got = {(rs["name"], rs["type"]): rs["records"] for rs in listed["record_sets"]}
    want = {key: rs["records"] for key, rs in record_sets.items()}
    if got != want or listed["total_count"] != len(want):
        raise TestFailure(f"listed record sets differ: got {got}, want {want}")
    print(f"  OK  {len(got)} record sets with their records")

    section("Resolve through BIND9")
    wait_for_serial(get_zone(tenant_id, zone_id)["soa_serial"])
    wait_for("www.example.com", "A", ["192.0.2.1"])
    wait_for("app.example.com", "CNAME", ["www.example.com."])
    wait_for("example.com", "NS", ["ns1.example.com.", "ns2.example.com."])
    wait_for("example.com", "MX", ["10 mail1.example.com.", "20 mail2.example.com."])
    wait_for("example.com", "TXT", ['"v=spf1 include:example.com ~all"'])
    wait_for("_sip._tcp.example.com", "SRV", ["10 60 5060 sip.example.com."])
    wait_for("example.com", "CAA", ['0 issue "letsencrypt.org"'])

    section("Update record set")
    www = record_sets[("www", "A")]
    path = f"/zones/{zone_id}/recordsets/{www['id']}"
    updated = api("PUT", path, tenant_id, {
        "records": [{"value": "192.0.2.2"}, {"value": "192.0.2.3"}], "version": www["version"],
    })
    if (updated["name"], updated["type"], updated["ttl"]) != ("www", "A", 300):
        raise TestFailure(f"update changed name/type/ttl: {updated}")
    wait_for("www.example.com", "A", ["192.0.2.2", "192.0.2.3"])

    section("Reject stale version and invalid input")
    api("PUT", path, tenant_id, {"records": [{"value": "192.0.2.9"}], "version": www["version"]}, expect=409)
    api("POST", f"/zones/{zone_id}/recordsets", tenant_id, {
        "name": "bad", "type": "A", "records": [{"value": "not-an-ip"}],
    }, expect=400)
    api("POST", f"/zones/{zone_id}/recordsets", tenant_id, {
        "name": "www", "type": "A", "records": [{"value": "192.0.2.4"}],
    }, expect=409)
    zone = get_zone(tenant_id, zone_id)
    api("PUT", f"/zones/{zone_id}", tenant_id, {"soa": {"refresh": 7200}, "version": zone["version"] - 1}, expect=409)
    print("  OK  409 / 400 returned")

    section("Update zone SOA")
    zone = api("PUT", f"/zones/{zone_id}", tenant_id, {"soa": {"refresh": 7200}, "version": zone["version"]})
    wait_for_serial(zone["soa_serial"])
    refresh = dig(ZONE, "SOA")[0].split()[3]
    if refresh != "7200":
        raise TestFailure(f"SOA refresh is {refresh}, want 7200")
    print("  OK  SOA refresh 7200")

    section("Delete record set")
    api("DELETE", f"/zones/{zone_id}/recordsets/{record_sets[('app', 'CNAME')]['id']}", tenant_id, expect=204)
    wait_for("app.example.com", "CNAME", [])

    section("Delete zone: removed from the catalog and from BIND9")
    api("DELETE", f"/zones/{zone_id}", tenant_id, expect=204)
    api("GET", f"/zones/{zone_id}", tenant_id, expect=404)
    wait_for(catalog_member(zone_id), "PTR", [])
    wait_for_status("www.example.com", "A", "REFUSED")

    section("Re-create zone with the same name")
    zone = api("POST", "/zones", tenant_id, {"name": ZONE})
    new_id = zone["id"]
    wait_for(catalog_member(new_id), "PTR", [ZONE])
    wait_for_serial(zone["soa_serial"])
    # Records of the deleted zone must not come back
    wait_for("www.example.com", "A", [])

    section("Tenant with zones cannot be deleted")
    api("DELETE", f"/admin/tenants/{tenant_id}", ADMIN_TENANT_ID, expect=409)
    print("  OK  409 while a zone remains")

    section("Delete re-created zone")
    api("DELETE", f"/zones/{new_id}", tenant_id, expect=204)
    wait_for_status(ZONE, "SOA", "REFUSED")

    section("Delete tenant")
    api("DELETE", f"/admin/tenants/{tenant_id}", ADMIN_TENANT_ID, expect=204)
    api("GET", f"/admin/tenants/{tenant_id}", ADMIN_TENANT_ID, expect=404)
    api("POST", "/zones", tenant_id, {"name": ZONE}, expect=403)
    reused = api("POST", "/admin/tenants", ADMIN_TENANT_ID, {"name": tenant_name, "description": "reused name"})
    api("DELETE", f"/admin/tenants/{reused['id']}", ADMIN_TENANT_ID, expect=204)
    print("  OK  deleted; zone creation 403; name reusable")

    print("\nAll checks passed.")


if __name__ == "__main__":
    try:
        main()
    except TestFailure as e:
        print(f"\nFAILED: {e}", file=sys.stderr)
        sys.exit(1)
