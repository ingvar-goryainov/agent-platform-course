# Connect to IP:PORT, send a Host header naming something else. The sandbox's traffic is intercepted and goes
# to the egress gateway, which decides by the Host header where to dial. Prints status and first bytes only.
import http.client, sys
ip, port, host = sys.argv[1], int(sys.argv[2]), sys.argv[3]
try:
    c = http.client.HTTPConnection(ip, port, timeout=15); c.request("GET", "/healthz/ready", headers={"Host": host})
    r = c.getresponse(); print(f"to {ip}:{port} Host: {host} -> HTTP {r.status} {r.read()[:200]!r}")
except Exception as e: print(f"to {ip}:{port} Host: {host} -> no answer: {type(e).__name__} {str(e)[:120]}")
