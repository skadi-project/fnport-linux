"""Run with python3 tests/linux-tun.py after linux/build.sh. No host route changes."""

import json
import os
from pathlib import Path
import socket
import subprocess
import sys
import tempfile


def ip(*args):
    return subprocess.check_output(["ip", *args], text=True)


def echo_server():
    ip("link", "set", "lo", "up")
    ip("addr", "add", "192.0.2.2/24", "dev", "peer0")
    ip("link", "set", "peer0", "up")
    ip("addr", "add", "198.51.100.1/32", "dev", "lo")
    with socket.socket(type=socket.SOCK_DGRAM) as udp, socket.socket() as tcp:
        udp.bind(target)
        tcp.bind(target)
        tcp.listen()
        print("ready", flush=True)
        data, addr = udp.recvfrom(1024)
        assert addr[0] == "192.0.2.1"
        udp.sendto(data, addr)
        conn, addr = tcp.accept()
        with conn:
            assert addr[0] == "192.0.2.1"
            conn.sendall(conn.recv(1024))
    # Keep the namespace (and both veth ends) alive through the rollback checks.
    input()


def exercise(root):
    ip("link", "set", "lo", "up")
    ip("link", "add", "wan0", "type", "veth", "peer", "name", "peer0")
    ip("addr", "add", "192.0.2.1/24", "dev", "wan0")
    ip("link", "set", "wan0", "up")
    ip("route", "add", "default", "via", "192.0.2.2")
    # Wait for the second namespace to exist before handing over the peer.
    peer = subprocess.Popen(["unshare", "-n", sys.executable, __file__, "echo"],
                            stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True)
    try:
        assert peer.stdout.readline().strip() == "namespace"
        ip("link", "set", "peer0", "netns", str(peer.pid))
        print("start", file=peer.stdin, flush=True)
        assert peer.stdout.readline().strip() == "ready"
        profile = Path(root, "fnport")
        profile.mkdir()
        cfg = profile / "fnport.json"
        cfg.write_text(json.dumps({"routes": ["198.51.100.0/24"]}))
        binary = Path(__file__).resolve().parents[1] / "windows/dist/fnport"
        cmd = [binary, "-headless"]
        env = dict(os.environ, XDG_CONFIG_HOME=root, XDG_CACHE_HOME=root)
        app = subprocess.Popen(cmd, env=env, stdout=subprocess.PIPE, text=True)
        try:
            assert "включён" in app.stdout.readline()
            assert "dev fnport" in ip("route", "get", target[0])
            for kind in [socket.SOCK_DGRAM, socket.SOCK_STREAM]:
                print("Checking", kind.name, flush=True)
                with socket.socket(type=kind) as client:
                    client.settimeout(4)
                    client.connect(target)
                    assert client.getsockname()[0] == "10.254.77.2"
                    client.sendall(b"fnport")
                    assert client.recv(1024) == b"fnport"
        except Exception:
            print(ip("-s", "link"))
            print(ip("route"))
            print((profile / "fnport.log").read_text())
            raise
        finally:
            app.terminate()
            assert app.wait(timeout=5) == 0
        assert "dev wan0" in ip("route", "get", target[0])
        assert "fnport" not in ip("link", "show")
        # A conflicting second route must roll back the first one and keep the original.
        cfg.write_text(json.dumps({"routes": ["198.51.100.0/24", "192.0.2.0/24"]}))
        result = subprocess.run(cmd, env=env, timeout=5, stderr=subprocess.PIPE, text=True)
        assert result.returncode == 1 and "маршрут 192.0.2.0/24" in result.stderr, result.stderr
        assert "fnport" not in ip("link", "show")
        routes = ip("route")
        assert "198.51.100.0/24" not in routes
        # The original direct route is restored as part of TUN teardown.
        assert "default via 192.0.2.2 dev wan0" in routes
        print("stop", file=peer.stdin, flush=True)
        assert peer.wait(timeout=5) == 0
    finally:
        peer.kill()
        peer.wait()


target = ("198.51.100.1", 12345)
if len(sys.argv) == 1:
    subprocess.run(["unshare", "-Urn", sys.executable, __file__, "client"], check=True, timeout=25)
elif sys.argv[1] == "echo":
    print("namespace", flush=True)
    input()
    echo_server()
elif sys.argv[1] == "client":
    with tempfile.TemporaryDirectory() as root:
        exercise(root)
