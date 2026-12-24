# GET a URL from inside the sandbox; print what the name resolves to there, the status and the first bytes.
import socket, sys, urllib.request, urllib.error
url = sys.argv[1]
host = url.split("/")[2].split(":")[0]
try: print("in the sandbox", host, "->", socket.gethostbyname(host))
except Exception as e: print("in the sandbox", host, "does not resolve:", e)
try:
    r = urllib.request.urlopen(url, timeout=15); print("HTTP", r.status, repr(r.read()[:120]))
except urllib.error.HTTPError as e: print("HTTP", e.code, repr(e.read()[:200]))
except Exception as e: print("no answer:", type(e).__name__, str(e)[:150])
