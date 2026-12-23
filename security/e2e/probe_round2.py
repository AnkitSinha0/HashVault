"""End-to-end probe of the second batch of fixes against the real binary."""
import hashlib, os, statistics, subprocess, sys, time, uuid
import requests

B = "http://127.0.0.1:28080"
API = B + "/api/v1"
bad = 0


def ck(name, ok, info=""):
    global bad
    bad += not ok
    print("PASS" if ok else "FAIL", name, info)


def register(email, pw="correct-horse-9"):
    return requests.post(API + "/auth/register", json=dict(name="Probe", email=email, password=pw))


tag = uuid.uuid4().hex[:8]
email = f"Mixed.Case.{tag}@Example.com"

# A20
r = register(email)
ck("A20 register", r.status_code == 201, r.status_code)
h = {"Authorization": "Bearer " + r.json()["data"]["access_token"]}
r = register(email.lower())
ck("A20 same email in other case is taken", r.status_code == 409, r.status_code)
r = requests.post(API + "/auth/login", json=dict(email=email.upper(), password="correct-horse-9"))
ck("A20 login in any case", r.status_code == 200, r.status_code)
r = register(f"long{tag}@example.com", "é" * 37)
ck("A20 74-byte password is 400, not 500", r.status_code == 400, r.text)


def login_ms(e):
    t = []
    for _ in range(7):
        s = time.perf_counter()
        requests.post(API + "/auth/login", json=dict(email=e, password="wrong-password-1"))
        t.append((time.perf_counter() - s) * 1000)
    return statistics.median(t)


known, unknown = login_ms(email), login_ms(f"nobody{tag}@example.com")
ck("A20 unknown email costs as much as a wrong password", unknown > known / 2, f"known {known:.0f} ms, unknown {unknown:.0f} ms")

# A27
r = requests.post(API + "/auth/login", data="x" * (2 << 20), headers={"Content-Type": "application/json"})
ck("A27 2 MiB body is 413", r.status_code == 413, r.status_code)

# A26
r = requests.get(B + "/health", headers={"X-Forwarded-For": "6.6.6.6"})
rid = r.headers.get("X-Request-ID", "")
ck("A26 request id returned", len(rid) == 16, rid)

# A23 + A24
dir_id = requests.post(API + "/folders", json=dict(name="d"), headers=h).json()["data"]["id"]
for name in ["b.txt", "a.txt", "c.txt"]:
    data = os.urandom(100)
    m = dict(file_name=name, mime_type="text/plain", size=100, checksum=hashlib.sha256(data).hexdigest(), folder_id=dir_id)
    i = requests.post(API + "/files/init-upload", json=m, headers=h).json()["data"]
    ck(f"A24 upload URL signed for the public host ({name})", i["upload_url"].startswith("http://127.0.0.1:29000/"), i["upload_url"][:40])
    requests.put(i["upload_url"], data=data, headers=i["upload_headers"]).raise_for_status()
    requests.post(API + "/files/confirm", json=m, headers=h).raise_for_status()
p1 = requests.get(API + "/files", params=dict(folder_id=dir_id, limit=2), headers=h).json()["data"]
p2 = requests.get(API + "/files", params=dict(folder_id=dir_id, limit=2, cursor=p1["next_cursor"]), headers=h).json()["data"]
names = [f["file_name"] for f in p1["files"] + p2["files"]]
ck("A23 list pages in name order", names == ["a.txt", "b.txt", "c.txt"] and "next_cursor" not in p2, names)
fid = p1["files"][0]["id"]
url = requests.get(f"{API}/files/{fid}/download", headers=h).json()["data"]["download_url"]
ck("A24 download works through the public host", url.startswith("http://127.0.0.1:29000/") and requests.get(url).status_code == 200)

# A21
r = requests.get(B + "/ready")
ck("A21 ready", r.status_code == 200, r.text)
subprocess.run(["docker", "exec", "hvfix-rabbitmq-1", "rabbitmqctl", "close_all_connections", "e2e"], check=True, capture_output=True)
seen_down = False
for _ in range(200):
    r = requests.get(B + "/ready")
    if r.status_code == 503:
        seen_down = True
        ck("A21 /ready names the broker while it is down", r.json().get("failing") == ["rabbitmq"], r.text)
    elif seen_down:
        break
    time.sleep(0.02)
ck("A21 broker loss was visible", seen_down)
for _ in range(100):
    if requests.get(B + "/ready").status_code == 200:
        break
    time.sleep(0.1)
ck("A21 ready again after reconnect", requests.get(B + "/ready").status_code == 200)
r = register(f"after-reconnect-{tag}@example.com")
ck("A21 register after reconnect", r.status_code == 201, r.status_code)
print("PROBE_EMAIL", email)
sys.exit(bad > 0)
