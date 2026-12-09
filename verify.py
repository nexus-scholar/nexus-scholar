"""Check the real form and SQLite outcomes with disposable synthetic state."""
from contextlib import closing
from http.cookiejar import CookieJar
from pathlib import Path
import hashlib
import json
import os
import re
import socket
import sqlite3
import subprocess
import time
from urllib import error, request, parse
import uuid

os.chdir(Path(__file__).resolve().parent)
env = os.environ.copy()
state = Path(".test-runs") / ("ris-" + uuid.uuid4().hex)
with closing(socket.socket()) as sock:
    sock.bind(("127.0.0.1", 0))
    port = str(sock.getsockname()[1])
env["APP_KEY"] = "base64:" + __import__("base64").b64encode(os.urandom(32)).decode()
base = "http://127.0.0.1:" + port
db_path = state / "nexus.sqlite"
state.mkdir(parents=True)
env.update(SERVER_PORT=port, SERVER_HOST="127.0.0.1", APP_URL=base,
           DATABASE_URL="sqlite:" + db_path.as_posix(), SESSION_DRIVER="database",
           CACHE_STORE="memory", QUEUE_CONNECTION="sync", APP_ENV="local",
           APP_DEBUG="false", OTEL_SDK_DISABLED="true", INERTIA_SSR="false")
binary = str(Path("nexus-app.exe").resolve())
client = request.build_opener(request.ProxyHandler({}), request.HTTPCookieProcessor(CookieJar()))


def send(path="/", data=None, headers=None):
    req = request.Request(base + path, data, headers or {})
    try:
        result = client.open(req, timeout=4)
    except error.HTTPError as exc:
        result = exc
    with result:
        return result.status, result.read().decode(), result.geturl()


def submit(ris, protocol):
    token = re.search(r'name="_token" value="([^"]+)"', send()[1])[1].encode()
    boundary = uuid.uuid4().hex
    parts = [
        (b'name="_token"', token),
        (b'name="ris"; filename="fixture.ris"', ris),
        (b'name="protocol"; filename="protocol.json"', protocol),
    ]
    raw = b"".join(b"--" + boundary.encode() + b"\r\nContent-Disposition: form-data; " +
                   header + b"\r\n\r\n" + data + b"\r\n" for header, data in parts)
    raw += b"--" + boundary.encode() + b"--\r\n"
    return send("/imports", raw, {"Content-Type": "multipart/form-data; boundary=" + boundary})


def check():
    protocol = Path("nexus/protocol.json").read_bytes()
    ris = Path("nexus/new-example.ris").read_bytes().replace(b"\n", b"\r\n")
    assert "Comparing two fictional archive workflows" in send()[1]
    status, page, url = submit(ris, protocol)
    assert status == 200 and "A second synthetic archive experiment" in page
    assert "RIS lines 1" in page and "Import verified" in page
    with sqlite3.connect(db_path) as con:
        row = con.execute("SELECT id,source,source_sha,protocol FROM audit_runs WHERE source=?", (ris,)).fetchone()
        assert row and row[1:] == (ris, "sha256:" + hashlib.sha256(ris).hexdigest(), protocol)
    print("PASS seeded run, new form import, exact CRLF bytes, SHA-256 and study lineage")
    assert submit(ris, json.dumps(json.loads(protocol), sort_keys=True).encode())[2] == url
    with sqlite3.connect(db_path) as con:
        assert con.execute("SELECT count(*) FROM audit_runs").fetchone()[0] == 2
    print("PASS repeat import preserves run and original protocol bytes")
    candidate = ris.replace(b"archive", b"catalog")
    assert submit(candidate, b'{"protocol_id":"unknown"}')[0] == 422
    assert submit(candidate, protocol[:-2]+b',"protocol_id":"duplicate"}')[0] == 422
    with sqlite3.connect(db_path) as con:
        assert con.execute("SELECT count(*) FROM audit_runs").fetchone()[0] == 2
        con.execute("CREATE TRIGGER break_lineage AFTER INSERT ON audit_runs BEGIN UPDATE audit_runs SET artifact=X'7B7D' WHERE id=NEW.id; END")
    print("PASS rejected protocol and duplicate-key JSON caused no writes")
    assert submit(candidate, protocol)[0] == 422
    with sqlite3.connect(db_path) as con:
        assert con.execute("SELECT count(*) FROM audit_runs").fetchone()[0] == 2
        con.execute("DROP TRIGGER break_lineage")
        con.execute("UPDATE audit_runs SET source=? WHERE id=?", (candidate, row[0]))
    page = send("/?run="+row[0])[1]
    assert "Source bytes" in page and "Study details are withheld" in page
    assert submit(ris, protocol)[0] == 422
    with sqlite3.connect(db_path) as con:
        assert con.execute("SELECT count(*) FROM audit_runs").fetchone()[0] == 2
    print("PASS broken lineage rolled back its insert; altered bytes flagged and replay refused")


def main():
    subprocess.run([binary, "migrate", "--force"], env=env, check=True)
    subprocess.run([binary, "db:seed", "--force"], env=env, check=True)
    with (db_path.parent / "server.log").open("wb") as log:
        proc = subprocess.Popen([binary], env=env, stdout=log, stderr=log)
        try:
            for _ in range(60):
                if proc.poll() is not None:
                    raise RuntimeError("Server stopped. Read " + str(db_path.parent / "server.log"))
                try:
                    send()
                    break
                except OSError:
                    time.sleep(.15)
            else:
                raise RuntimeError("Server did not answer")
            login = send("/login")[1]
            token = re.search(r'name="_token" value="([^"]+)"', login)[1]
            body = parse.urlencode(dict(_token=token, email="owner@nexus.local", password="nexus-owner-demo")).encode()
            assert send("/login", body)[0] == 200
            check()
        finally:
            proc.terminate()
            proc.wait(timeout=10)


if __name__ == "__main__":
    main()
