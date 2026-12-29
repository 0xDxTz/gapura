#!/usr/bin/env python3
"""What a browser with an empty cache receives when it opens an address.

    page-weight.py http://192.0.2.1/login

Prints JSON. Bytes are what came over the wire: headers and compressed bodies,
as Chrome counts them. It needs Google Chrome and nothing else.
"""

import fcntl
import json
import os
import select
import subprocess
import sys
import tempfile
import time
from urllib.parse import urlsplit

QUIET = 3  # seconds without a request in flight, after the load event
LIMIT = 60


class Browser:
    """Speaks the DevTools protocol over file descriptors 3 and 4: JSON, each message ended by a zero byte."""

    def __init__(self, profile):
        # High numbers, so that putting them at 3 and 4 in the child cannot overwrite one another.
        def pipe():
            return [fcntl.fcntl(end, fcntl.F_DUPFD_CLOEXEC, 100) for end in os.pipe()]

        (child_in, self.out), (self.into, child_out) = pipe(), pipe()

        def place():
            os.dup2(child_in, 3)
            os.dup2(child_out, 4)

        self.process = subprocess.Popen(
            ["google-chrome", "--headless=new", "--no-sandbox", "--remote-debugging-pipe", f"--user-data-dir={profile}",
             "--no-first-run", "--disable-background-networking", "--disable-component-update", "--disable-sync",
             "--disable-extensions", "--window-size=1280,900", "about:blank"],
            stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
            preexec_fn=place, close_fds=False,
        )
        os.close(child_in)
        os.close(child_out)
        self.buffer, self.last, self.events = b"", 0, []

    def read(self, timeout):
        """The next message, or None."""
        while b"\0" not in self.buffer:
            if not select.select([self.into], [], [], timeout)[0]:
                return None
            data = os.read(self.into, 1 << 20)
            if not data:
                raise SystemExit("Chrome ended early.")
            self.buffer += data
        message, self.buffer = self.buffer.split(b"\0", 1)
        return json.loads(message)

    def call(self, method, session=None, **params):
        self.last += 1
        message = {"id": self.last, "method": method, "params": params}
        if session:
            message["sessionId"] = session
        os.write(self.out, json.dumps(message).encode() + b"\0")
        while True:
            answer = self.read(30)
            if answer is None:
                raise SystemExit(f"Chrome does not answer {method}.")
            if answer.get("id") == self.last:
                if "error" in answer:
                    raise SystemExit(f"{method}: {answer['error']}")
                return answer["result"]
            self.events.append(answer)

    def event(self, timeout):
        return self.events.pop(0) if self.events else self.read(timeout)


def visit(url, profile):
    chrome = Browser(profile)
    try:
        version = chrome.call("Browser.getVersion")["product"]
        target = chrome.call("Target.createTarget", url="about:blank")["targetId"]
        session = chrome.call("Target.attachToTarget", targetId=target, flatten=True)["sessionId"]
        chrome.call("Network.enable", session)
        chrome.call("Page.enable", session)
        chrome.call("Page.navigate", session, url=url)

        requests, loaded, quiet_since, begin = {}, False, time.monotonic(), time.monotonic()
        while time.monotonic() - begin < LIMIT:
            waiting = any(not r["done"] for r in requests.values())
            if loaded and not waiting and time.monotonic() - quiet_since > QUIET:
                break
            message = chrome.event(0.25)
            if message is None or message.get("sessionId") != session:
                continue
            method, p = message.get("method", ""), message.get("params", {})
            if not method.startswith("Network."):
                loaded = loaded or method == "Page.loadEventFired"
                continue
            key = p.get("requestId")
            if method == "Network.requestWillBeSent":
                quiet_since = time.monotonic()
                if not p["request"]["url"].startswith("http"):
                    continue
                before = requests.get(key)
                if before and "redirectResponse" in p:  # one id for the whole chain
                    before.update(done=True, status=p["redirectResponse"]["status"], bytes=p["redirectResponse"]["encodedDataLength"])
                    requests[f"{key} {len(requests)}"] = before
                requests[key] = {"url": p["request"]["url"], "type": p.get("type"), "status": None, "bytes": 0, "encoding": None, "done": False}
            elif key in requests:
                r = requests[key]
                if method == "Network.responseReceived":
                    headers = {k.lower(): v for k, v in p["response"]["headers"].items()}
                    r.update(status=p["response"]["status"], encoding=headers.get("content-encoding"))
                elif method == "Network.requestServedFromCache":
                    del requests[key]
                elif method in ("Network.loadingFinished", "Network.loadingFailed"):
                    r.update(done=True, bytes=round(p.get("encodedDataLength", 0)))
                    if method == "Network.loadingFailed":
                        r["failed"] = p.get("errorText")
                    quiet_since = time.monotonic()
        final = chrome.call("Runtime.evaluate", session, expression="location.href + ' ' + document.title")["result"]["value"]
        # Whether a password can be typed is the plainest proof that this is a login page and not an error.
        form = chrome.call("Runtime.evaluate", session, expression="!!document.querySelector('input[type=password]')")["result"]["value"]
        return version, final, form, list(requests.values())
    finally:
        chrome.process.kill()
        chrome.process.wait()


def main():
    url = sys.argv[1]
    with tempfile.TemporaryDirectory(ignore_cleanup_errors=True) as profile:
        version, final, form, requests = visit(url, profile)
    host = urlsplit(url).netloc
    print(json.dumps({
        "url": url,
        "status": next((r["status"] for r in requests if r["status"] not in (301, 302)), None),
        "opened": final,
        "has_password_field": form,
        "browser": version,
        "bytes": sum(r["bytes"] for r in requests),
        "requests": len(requests),
        "from_other_hosts": sum(urlsplit(r["url"]).netloc != host for r in requests),
        "list": [{k: v for k, v in r.items() if k != "done"} for r in requests],
    }, indent=1))
    if not form:
        raise SystemExit(f"{final} has no password field.")


main()
