#!/usr/bin/env python3
"""One person uses a panel: bench/run.sh starts this for the second part of a run.

    use.py gapura|pterodactyl|pelican|calagopus http://192.0.2.1/login

It signs in as the administrator with a password, as a browser does, and keeps
the session's cookies. Through the panel's own API it creates a Minecraft server
(Paper), accepts the EULA, starts it and waits until it runs. Then it opens the
console over the panel's own WebSocket and, every five seconds, asks for the page
of the server and for what the API says about it. That is the same for everyone.

Files in STATE: "game" holds the id of the server, "ready" appears when all of
that works. SIGUSR1 starts the counting anew, SIGTERM ends it and writes
session.json. Needs nothing but Python.
"""

import base64
import html
import http.cookiejar
import json
import os
import re
import signal
import socket
import statistics
import struct
import subprocess
import sys
import threading
import time
import urllib.error
import urllib.request
import zlib
from urllib.parse import quote, unquote, urlsplit

STATE = os.environ["STATE"]
EVERY = 5  # seconds from one look at the page to the next
# The same game for all four: this Minecraft version, in the newest build Paper has of it, with this much memory.
MINECRAFT = os.environ.get("USE_MINECRAFT", "26.3")
MEMORY, DISK = 2048, 10240  # MiB
# The three with Wings get the same egg, so that the container of the game is the same too. Pterodactyl has it built in.
EGG = os.environ.get("USE_EGG", "https://raw.githubusercontent.com/pterodactyl/panel/v2.0.0/database/Seeders/eggs/minecraft/egg-paper.json")
AGENT = "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/158.0.0.0 Safari/537.36"


def say(text):
    print(text, flush=True)


def wait_for(seconds, what, check):
    """Calls check until it returns something; a failed request is a no."""
    end, last = time.monotonic() + seconds, None
    while time.monotonic() < end:
        try:
            last = check()
            if last:
                say(f"ok: {what}")
                return last
        except (Refused, OSError) as problem:
            last = problem
        time.sleep(2)
    raise SystemExit(f"Gave up waiting: {what} ({last})")


class Refused(Exception):
    pass


class Browser:
    """Keeps cookies, and says where it comes from, as browsers do."""

    def __init__(self, origin):
        self.origin = origin
        self.jar = http.cookiejar.CookieJar()
        self.opener = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(self.jar))

    def cookie(self, name):
        return next((c.value for c in self.jar if c.name == name), None)

    def request(self, method, path, body=None, page=False, **headers):
        head = {"User-Agent": AGENT, "Referer": self.origin + "/", "Accept-Encoding": "gzip"}
        head["Accept"] = "text/html,application/xhtml+xml" if page else "application/json"
        if method != "GET":
            head["Origin"] = self.origin
        if not page:
            head["X-Requested-With"] = "XMLHttpRequest"
            if token := self.cookie("XSRF-TOKEN"):  # Laravel
                head["X-XSRF-TOKEN"] = unquote(token)
        if body is not None:
            head["Content-Type"] = "text/plain" if isinstance(body, bytes) else "application/json"
            body = body if isinstance(body, bytes) else json.dumps(body).encode()
        head.update({k.replace("_", "-"): v for k, v in headers.items()})
        try:
            with self.opener.open(urllib.request.Request(self.origin + path, body, head, method=method), timeout=60) as answer:
                data, self.wire, self.final = answer.read(), answer.headers, answer.url
        except urllib.error.HTTPError as problem:
            text = problem.read()
            if problem.headers.get("Content-Encoding") == "gzip":
                text = zlib.decompress(text, 31)
            raise Refused(f"{method} {path}: {problem.code} {text[:600].decode(errors='replace')}") from None
        self.size = len(data)
        return zlib.decompress(data, 31) if self.wire.get("Content-Encoding") == "gzip" else data

    def get(self, path):
        return json.loads(self.request("GET", path))

    def send(self, method, path, body=None, **headers):
        data = self.request(method, path, body, **headers)
        return json.loads(data) if data.strip() else None


class WebSocket:
    """A client for RFC 6455 that offers compression as Chrome does and answers pings."""

    def __init__(self, url, origin, cookies="", heard=None):
        parts = urlsplit(url)
        self.heard, self.open, self.messages, self.bytes = heard, True, 0, 0
        self.lock = threading.Lock()
        self.s = socket.create_connection((parts.hostname, parts.port or 80), timeout=20)
        ask = [f"GET {parts.path}{'?' + parts.query if parts.query else ''} HTTP/1.1", f"Host: {parts.netloc}", "Upgrade: websocket",
               "Connection: Upgrade", f"Origin: {origin}", f"User-Agent: {AGENT}", "Sec-WebSocket-Version: 13",
               f"Sec-WebSocket-Key: {base64.b64encode(os.urandom(16)).decode()}",
               "Sec-WebSocket-Extensions: permessage-deflate; client_max_window_bits"]
        if cookies:
            ask.append(f"Cookie: {cookies}")
        self.s.sendall(("\r\n".join(ask) + "\r\n\r\n").encode())
        head = b""
        while b"\r\n\r\n" not in head:
            more = self.s.recv(4096)
            if not more:
                raise Refused("The WebSocket was closed during the handshake.")
            head += more
        head, self.buffer = head.split(b"\r\n\r\n", 1)
        if b" 101 " not in head.split(b"\r\n")[0]:
            raise Refused(f"The WebSocket was refused: {head[:300]!r}")
        agreed = next((line for line in head.decode().lower().split("\r\n") if line.startswith("sec-websocket-extensions:")), "")
        self.deflate, self.forgets = "permessage-deflate" in agreed, "server_no_context_takeover" in agreed
        self.inflater = zlib.decompressobj(-15)
        self.s.settimeout(None)
        threading.Thread(target=self.listen, daemon=True).start()

    def take(self, n):
        while len(self.buffer) < n:
            more = self.s.recv(65536)
            if not more:
                raise OSError("closed")
            self.buffer += more
        data, self.buffer = self.buffer[:n], self.buffer[n:]
        return data

    def listen(self):
        message, squeezed = b"", False
        try:
            while True:
                first, second = self.take(2)
                size = second & 127
                if size == 126:
                    size = struct.unpack(">H", self.take(2))[0]
                elif size == 127:
                    size = struct.unpack(">Q", self.take(8))[0]
                data, kind = self.take(size), first & 15
                if kind == 9:
                    self.frame(10, data)
                elif kind == 8:
                    raise OSError(f"closed by the server: {data[2:].decode(errors='replace')}")
                elif kind in (0, 1, 2):
                    if kind:
                        message, squeezed = b"", bool(first & 64)
                    message += data
                    self.bytes += len(data)
                    if first & 128:
                        if squeezed:
                            if self.forgets:
                                self.inflater = zlib.decompressobj(-15)
                            message = self.inflater.decompress(message + b"\0\0\xff\xff")
                        self.messages += 1
                        self.heard(json.loads(message))
        except (OSError, ValueError) as problem:
            if self.open:
                say(f"The console closed: {problem}")
        self.open = False

    def frame(self, kind, data):
        mask = os.urandom(4)
        head = bytes([128 | kind]) + (bytes([128 | len(data)]) if len(data) < 126 else b"\xfe" + struct.pack(">H", len(data)))
        with self.lock:
            self.s.sendall(head + mask + bytes(b ^ mask[i % 4] for i, b in enumerate(data)))

    def send(self, message):
        self.frame(1, json.dumps(message).encode())

    def close(self):
        self.open = False
        self.s.close()


class Panel:
    def __init__(self, origin, password):
        self.web, self.password = Browser(origin), password
        self.ip = urlsplit(origin).hostname
        self.lines, self.events = [], {}
        self.socket = None

    def egg(self):
        with urllib.request.urlopen(EGG, timeout=30) as answer:
            egg = json.load(answer)
        values = {v["env_variable"]: v["default_value"] for v in egg["variables"]}
        return egg, values | {"MINECRAFT_VERSION": MINECRAFT}

    def heard(self, message):  # from Wings
        event, args = message["event"], message.get("args") or []
        self.events[event] = self.events.get(event, 0) + 1
        if event == "console output":
            self.lines += args
        elif event == "token expiring":  # after nine minutes; the page asks for a new one too
            threading.Thread(target=lambda: self.socket.send({"event": "auth", "args": [self.ticket()[0]]}), daemon=True).start()
        elif event in ("token expired", "jwt error", "daemon error"):
            say(f"Wings says: {event} {args}")

    def connect(self):  # to Wings, with a ticket from the panel
        token, url = self.ticket()
        self.socket = WebSocket(url, self.web.origin, heard=self.heard)
        self.socket.send({"event": "auth", "args": [token]})
        wait_for(20, "the console lets us in", lambda: self.events.get("auth success"))
        self.socket.send({"event": "send logs", "args": [None]})
        self.socket.send({"event": "send stats", "args": [None]})

    def type(self, command):
        self.socket.send({"event": "send command", "args": [command]})

    def works(self):
        """A command goes in and the game's answer comes out."""
        before = len(self.lines)
        self.type("list")
        wait_for(20, "the game answers in the console", lambda: any("players online" in line for line in self.lines[before:]))


class Gapura(Panel):
    def login(self):
        self.web.send("POST", "/api/auth/login", {"login": "admin", "password": self.password})

    def create(self):
        server = self.web.send("POST", "/api/servers", {
            "name": "Benchmark", "description": "", "template_id": "minecraft-paper", "variables": {"EULA": "true", "VERSION": MINECRAFT},
            "limits": {"memory_mb": MEMORY, "cpu_percent": 0, "disk_mb": DISK}, "start_after_install": True})
        self.id = server["id"]
        self.page, self.api = f"/servers/{self.id}", f"/api/servers/{self.id}"

    def running(self):
        state = self.web.get(self.api)["state"]
        if state == "install_failed":
            raise SystemExit("The installation of the game failed.")
        return state == "running"

    def heard(self, message):
        kind = message["type"]
        self.events[kind] = self.events.get(kind, 0) + 1
        self.lines += [line["text"] for line in message.get("lines") or []]

    def connect(self):
        cookies = "; ".join(f"{c.name}={c.value}" for c in self.web.jar)
        self.socket = WebSocket(self.web.origin.replace("http", "ws", 1) + self.api + "/ws", self.web.origin, cookies, self.heard)
        wait_for(20, "the console lets us in", lambda: self.events.get("hello"))

    def type(self, command):
        self.socket.send({"type": "command", "command": command})


class Pterodactyl(Panel):
    """Its client API, which Pelican still shares."""

    def login(self):
        # Its login form wants Google reCAPTCHA by default, which is there to keep scripts out. Who runs the panel can turn
        # it off in its settings, which are in the Compose file here. That replaces the container of the panel, so it
        # starts again. The first part is over by now, and had the default.
        file, line = "/opt/pterodactyl/compose.yaml", '  APP_ENVIRONMENT_ONLY: "true"\n'
        with open(file) as compose:
            text = compose.read()
        if line not in text:
            raise SystemExit("The Compose file has changed.")
        with open(file, "w") as compose:
            compose.write(text.replace(line, line + '  RECAPTCHA_ENABLED: "false"\n'))
        subprocess.run(["docker", "compose", "-f", file, "up", "-d", "--wait", "panel"], check=True)
        wait_for(120, "the login page answers", lambda: self.web.request("GET", "/auth/login", page=True))
        answer = self.web.send("POST", "/auth/login", {"user": "admin", "password": self.password})
        if not answer["data"]["complete"]:
            raise SystemExit("The administrator cannot sign in.")

    def order(self, egg, values, startup):
        return {"name": "Benchmark", "description": "", "docker_image": egg["docker_images"]["Java 25"], "startup": startup, "environment": values}

    def create(self):
        egg, values = self.egg()
        self.web.send("POST", "/api/admin/nodes/1/allocations", {"ip": [self.ip], "ports": ["25565"]})
        port = self.web.get("/api/admin/nodes/1/allocations")["data"][0]
        found = next(e for e in self.web.get("/api/admin/eggs?per_page=100")["data"] if e["attributes"]["name"] == "Paper")
        owner = self.web.get("/api/application/users")["data"][0]["attributes"]["id"]
        self.web.send("POST", "/api/admin/servers", self.order(egg, values, egg["startup"]) | {
            "owner_id": owner, "egg_id": found["attributes"]["id"], "memory": MEMORY, "swap": 0, "disk": DISK, "io": 500, "cpu": 0,
            "threads": None, "database_limit": 0, "allocation_limit": 0, "backup_limit": 0, "primary_allocation_id": port["attributes"]["id"],
            "start_on_completion": False})
        self.start()

    def start(self):
        server = wait_for(30, "the server is in the list", lambda: self.web.get("/api/client")["data"])[0]["attributes"]
        self.id = server["uuid"]
        self.page, self.api = f"/server/{server['identifier']}", f"/api/client/servers/{server['identifier']}"
        wait_for(600, "the game is installed", self.installed)
        self.web.request("POST", self.api + "/files/write?file=" + quote("/eula.txt"), b"eula=true\n")
        self.web.send("POST", self.api + "/power", {"signal": "start"})

    def installed(self):
        server = self.web.get(self.api)["attributes"]
        if server.get("status") in ("install_failed", "reinstall_failed"):
            raise SystemExit("The installation of the game failed.")
        return not server.get("is_installing") and not server.get("status")

    def running(self):
        return self.web.get(self.api + "/resources")["attributes"]["current_state"] == "running"

    def ticket(self):
        data = self.web.get(self.api + "/websocket")["data"]
        return data["token"], data["socket"]


class Pelican(Pterodactyl):
    def login(self):
        # The form is a Livewire component. This sends what the browser sends when somebody fills it in.
        page = self.web.request("GET", "/login", page=True).decode()
        snapshot = next(s for s in map(html.unescape, re.findall(r'wire:snapshot="([^"]+)"', page)) if "login" in json.loads(s)["memo"]["name"].lower())
        where = re.search(r'data-update-uri="([^"]+)"', page) or re.search(r'"uri":"([^"]+)"', page)
        csrf = re.search(r'data-csrf="([^"]+)"', page) or re.search(r'"csrf":"([^"]+)"', page) or re.search(r'name="csrf-token" content="([^"]+)"', page)
        path = urlsplit(where[1].replace("\\/", "/")).path
        answer = self.web.send("POST", path, {"_token": csrf[1], "components": [{
            "snapshot": snapshot, "updates": {"data.login": "admin", "data.password": self.password},
            "calls": [{"path": "", "method": "authenticate", "params": [], "metadata": {}}]}]}, X_Livewire="1")
        if "redirect" not in answer["components"][0]["effects"]:
            raise SystemExit("The administrator cannot sign in.")

    def create(self):
        egg, values = self.egg()
        made = self.web.request("POST", "/api/application/eggs/import", json.dumps(egg).encode(), Content_Type="application/json")
        made = json.loads(made)["attributes"]["id"]
        self.web.send("POST", "/api/application/nodes/1/allocations", {"ip": self.ip, "ports": ["25565"]})
        port = self.web.get("/api/application/nodes/1/allocations")["data"][0]["attributes"]["id"]
        owner = self.web.get("/api/application/users")["data"][0]["attributes"]["id"]
        self.web.send("POST", "/api/application/servers", self.order(egg, values, egg["startup"]) | {
            "user": owner, "egg": made, "limits": {"memory": MEMORY, "swap": 0, "disk": DISK, "io": 500, "cpu": 0, "threads": None},
            "feature_limits": {"databases": 0, "allocations": 0, "backups": 0}, "allocation": {"default": port}, "start_on_completion": False})
        self.start()
        self.page += "/console"


class Calagopus(Panel):
    def login(self):
        answer = self.web.send("POST", "/api/auth/login", {"user": "admin", "password": self.password})
        if answer["type"] != "completed":
            raise SystemExit("The administrator cannot sign in.")

    def create(self):
        egg, values = self.egg()
        node = self.web.get("/api/admin/nodes")["nodes"]["data"][0]["uuid"]
        owner = self.web.get("/api/client/account")["user"]["uuid"]
        nest = self.web.send("POST", "/api/admin/nests", {"author": "bench@example.com", "name": "Minecraft", "description": None})["nest"]["uuid"]
        made = self.web.send("POST", f"/api/admin/nests/{nest}/eggs/import/url", {"urls": [EGG]})
        if not made["eggs"]:
            raise SystemExit(f"The egg was not taken: {made['failures']}")
        self.web.send("POST", f"/api/admin/nodes/{node}/allocations", {"ip": self.ip, "ip_alias": None, "ports": [25565]})
        port = self.web.get(f"/api/admin/nodes/{node}/allocations")["allocations"]["data"][0]["uuid"]
        server = self.web.send("POST", "/api/admin/servers", {
            "node_uuid": node, "owner_uuid": owner, "egg_uuid": made["eggs"][0]["uuid"], "backup_configuration_uuid": None,
            "allocation_uuid": port, "allocation_uuids": [], "start_on_completion": False, "skip_installer": False, "external_id": None,
            "name": "Benchmark", "description": None,
            "limits": {"cpu": 0, "memory": MEMORY, "memory_overhead": 0, "swap": 0, "disk": DISK, "io_weight": None}, "pinned_cpus": [],
            "startup": egg["startup"], "image": egg["docker_images"]["Java 25"], "timezone": None, "trash": None,
            "hugepages_passthrough_enabled": False, "kvm_passthrough_enabled": False,
            "feature_limits": {"allocations": 0, "databases": 0, "backups": 0, "schedules": 0},
            "variables": [{"env_variable": k, "value": v or ""} for k, v in values.items()]})["server"]
        self.id = server["uuid"]
        self.page, self.api = f"/server/{server['uuid_short']}", f"/api/client/servers/{self.id}"
        wait_for(600, "the game is installed", self.installed)
        self.web.request("POST", self.api + "/files/write?file=" + quote("/eula.txt"), b"eula=true\n")
        self.web.send("POST", self.api + "/power", {"action": "start"})

    def installed(self):
        status = self.web.get(self.api)["server"]["status"]
        if status == "install_failed":
            raise SystemExit("The installation of the game failed.")
        return status is None

    def running(self):
        return self.web.get(self.api + "/resources")["resources"]["state"] == "running"

    def ticket(self):
        data = self.web.get(self.api + "/websocket")
        return data["token"], data["url"]


def main():
    contender, login = sys.argv[1:]
    parts = urlsplit(login)
    with open("/run/gapura-bench-password") as file:
        password = file.read()
    panel = {"gapura": Gapura, "pterodactyl": Pterodactyl, "pelican": Pelican, "calagopus": Calagopus}[contender](f"{parts.scheme}://{parts.netloc}", password)

    counts, over = {}, threading.Event()

    def reset(*_):
        counts.update(begin=time.monotonic(), page=[], api=[], page_bytes=0, api_bytes=0, failed=0, messages=panel.socket.messages, bytes=panel.socket.bytes,
                      events=dict(panel.events))

    panel.login()
    say("ok: signed in")
    panel.create()
    with open(f"{STATE}/game", "w") as file:
        file.write(panel.id)
    wait_for(600, "the game runs", panel.running)
    panel.connect()
    panel.works()
    reset()
    signal.signal(signal.SIGUSR1, reset)
    signal.signal(signal.SIGTERM, lambda *_: over.set())

    def look(name, path, page):
        begin = time.monotonic()
        try:
            data = panel.web.request("GET", path, page=page)
            # Somebody who is no longer signed in gets another page, or an answer without this server in it.
            if (page and urlsplit(panel.web.final).path != path) or (not page and panel.id.encode() not in data):
                raise Refused(f"{path} led to {panel.web.final}")
            counts[name].append(time.monotonic() - begin)
            counts[f"{name}_bytes"] += panel.web.size
        except (Refused, OSError) as problem:
            counts["failed"] += 1
            say(f"failed: {problem}")

    look("page", panel.page, True)
    look("api", panel.api, False)
    if counts["failed"]:
        raise SystemExit("The page of the server does not open.")
    say(f"ok: the page is {panel.page}, the API says {counts['api_bytes']} bytes about the server")
    open(f"{STATE}/ready", "w").close()

    turn = time.monotonic()
    while not over.is_set():
        turn += EVERY
        if over.wait(max(0, turn - time.monotonic())):
            break
        look("page", panel.page, True)
        look("api", panel.api, False)

    seconds = time.monotonic() - counts["begin"]
    result = {
        "every_s": EVERY, "counted_s": round(seconds), "page": panel.page.replace(panel.id, "ID"), "page_requests": len(counts["page"]),
        "api_requests": len(counts["api"]), "failed": counts["failed"],
        "page_ms": round(statistics.median(counts["page"]) * 1000, 1), "api_ms": round(statistics.median(counts["api"]) * 1000, 1),
        "page_bytes": round(counts["page_bytes"] / len(counts["page"])), "api_bytes": round(counts["api_bytes"] / len(counts["api"])),
        "console_compressed": panel.socket.deflate, "console_messages": panel.socket.messages - counts["messages"],
        "console_bytes": panel.socket.bytes - counts["bytes"],
        "console_events": {k: v - counts["events"].get(k, 0) for k, v in panel.events.items() if v > counts["events"].get(k, 0)},
        "minecraft": next((m[1] for line in panel.lines if (m := re.search(r"running Paper version (\S+)", line))), None),
    }
    still = panel.socket.open
    if still:
        panel.works()
    with open(f"{STATE}/session.json", "w") as file:
        json.dump(result, file, indent=1)
    if not still or counts["failed"]:
        raise SystemExit("The console or a request failed during the window.")


main()
