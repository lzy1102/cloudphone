#!/usr/bin/env python3
"""Quick scrcpy frame diagnostic - 15 seconds, no pkill"""
import socket, struct, select, time, subprocess, os, sys, threading

def main():
    ADB = ["adb", "-s", "cloudphone-D69DB9DCB:5555"]
    port = 27997

    print(f"[INIT] Starting scrcpy diagnostic...", flush=True)

    # Push JAR
    print(f"[PUSH] Pushing scrcpy-server.jar...", flush=True)
    r = subprocess.run(ADB + ["push", "/usr/local/share/scrcpy/scrcpy-server.jar", "/data/local/tmp/scrcpy-server.jar"],
                       capture_output=True, timeout=10)
    print(f"[PUSH] push rc={r.returncode}", flush=True)

    # Kill existing scrcpy server on device
    print(f"[KILL] Killing existing scrcpy server on device...", flush=True)
    subprocess.run(ADB + ["shell", "pkill -9 -f scrcpy.Server 2>/dev/null"], capture_output=True, timeout=10)
    time.sleep(2)

    # Setup port forward
    print(f"[PORT] Removing old forwards...", flush=True)
    subprocess.run(ADB + ["forward", "--remove", f"tcp:{port}"], capture_output=True, timeout=5)
    time.sleep(1)
    print(f"[PORT] Setting up port forward tcp:{port} -> localabstract:scrcpy", flush=True)
    r = subprocess.run(ADB + ["forward", f"tcp:{port}", "localabstract:scrcpy"], capture_output=True, timeout=5)
    print(f"[PORT] forward rc={r.returncode} stderr={r.stderr.decode()[:100]}", flush=True)

    # Start scrcpy
    print(f"[START] Starting scrcpy server...", flush=True)
    cmd = ADB + [
        "shell", "CLASSPATH=/data/local/tmp/scrcpy-server.jar",
        "app_process", "/", "com.genymobile.scrcpy.Server", "3.3.4",
        "log_level=verbose", "max_size=720", "video_bit_rate=2000000", "max_fps=10",
        "tunnel_forward=true", "send_device_meta=true", "send_frame_meta=true",
        "send_dummy_byte=true", "audio=false", "control=false",
        "cleanup=true", "power_off_on_close=false", "clipboard_autosync=false",
    ]
    print(f"[START] cmd={' '.join(cmd)}", flush=True)
    srv = subprocess.Popen(cmd, stdout=subprocess.PIPE, stderr=subprocess.PIPE)
    print(f"[START] scrcpy PID={srv.pid}", flush=True)

    # Background thread to read stderr
    stderr_lines = []
    def read_stderr():
        try:
            for line in srv.stderr:
                text = line.decode("utf-8", errors="replace").rstrip()
                if text:
                    stderr_lines.append(text)
                    print(f"[STDERR] {text}", flush=True)
        except:
            pass
    t = threading.Thread(target=read_stderr, daemon=True)
    t.start()

    # Wait for ready - read stdout
    print(f"[WAIT] Waiting for server ready (up to 15s)...", flush=True)
    ready = False
    start = time.time()
    while time.time() - start < 15:
        srv.poll()
        if srv.returncode is not None:
            print(f"[CRASH] scrcpy exited with rc={srv.returncode}", flush=True)
            break
        r, _, _ = select.select([srv.stdout], [], [], 1.0)
        if r:
            line = srv.stdout.readline().decode(errors="replace").rstrip()
            if line:
                print(f"[STDOUT] {line}", flush=True)
                if "Device:" in line:
                    ready = True
                    print(f"[READY] scrcpy server is ready!", flush=True)
                    break

    if not ready:
        print(f"[FAIL] scrcpy not ready, checking process...", flush=True)
        srv.poll()
        if srv.returncode is not None:
            print(f"[FAIL] scrcpy crashed, rc={srv.returncode}", flush=True)
        else:
            print(f"[FAIL] timeout waiting for ready", flush=True)
        srv.terminate()
        try: srv.wait(timeout=3)
        except: srv.kill()
        return

    # Wait a moment after ready, then connect
    time.sleep(1)
    print(f"[CONNECT] Connecting to 127.0.0.1:{port}...", flush=True)
    try:
        s = socket.socket()
        s.settimeout(10)
        s.connect(("127.0.0.1", port))
        print(f"[CONNECT] connected!", flush=True)
    except Exception as e:
        print(f"[FAIL] connect error: {e}", flush=True)
        srv.terminate(); return

    # Check server is still alive after connect
    srv.poll()
    if srv.returncode is not None:
        print(f"[WARN] scrcpy already exited rc={srv.returncode} before reading proto!", flush=True)

    # Read dummy byte
    print(f"[PROTO] Reading dummy byte (1 byte)...", flush=True)
    r, _, _ = select.select([s], [], [], 10)
    if not r:
        print(f"[FAIL] 10s timeout waiting for dummy byte", flush=True)
        s.close(); srv.terminate(); return
    d = s.recv(1)
    if not d:
        print(f"[FAIL] EOF on dummy byte - socket closed by server", flush=True)
        srv.poll()
        if srv.returncode is not None:
            print(f"[INFO] scrcpy rc={srv.returncode} (6=SIGABRT)", flush=True)
        else:
            print(f"[INFO] scrcpy still running but socket closed", flush=True)
        s.close(); srv.terminate(); return
    print(f"[PROTO] dummy=0x{d[0]:02x} (expected 0x00)", flush=True)

    # Read device name
    print(f"[PROTO] Reading device name (64 bytes)...", flush=True)
    dn = _read(s, 64, 10)
    if dn is None:
        s.close(); srv.terminate(); return
    name = dn.rstrip(b'\x00')
    print(f"[PROTO] device={name.decode()}", flush=True)

    # Read codec meta
    print(f"[PROTO] Reading codec meta (12 bytes)...", flush=True)
    cm = _read(s, 12, 10)
    if cm is None:
        s.close(); srv.terminate(); return
    cid, w, h = struct.unpack(">III", cm)
    codec_str = cid.to_bytes(4, 'big').decode('ascii', errors='replace')
    print(f"[PROTO] codec={codec_str} (0x{cid:08x}), {w}x{h}", flush=True)

    # Frame loop 15s
    print(f"[FRAME] Starting frame loop (15s)...", flush=True)
    t0 = time.time()
    frames = 0
    while time.time() - t0 < 15:
        elapsed = time.time() - t0
        srv.poll()
        if srv.returncode is not None:
            print(f"[{elapsed:.0f}s] SERVER DIED rc={srv.returncode}", flush=True)
            break

        r, _, _ = select.select([s], [], [], 1)
        if not r:
            print(f"[{elapsed:.0f}s] no data (waiting...)", flush=True)
            continue

        pk = s.recv(1, socket.MSG_PEEK)
        if not pk:
            print(f"[{elapsed:.0f}s] EOF on socket!", flush=True)
            break

        hdr = _read(s, 12, 5)
        if hdr is None: break
        pf, ps = struct.unpack(">qi", hdr)
        ft = "CFG" if pf & (1<<63) else ("KEY" if pf & (1<<62) else "P")
        pts = pf & 0x3FFFFFFFFFFFFFFF
        frames += 1
        print(f"[{elapsed:.0f}s] frame#{frames} pts={pts} size={ps} type={ft}", flush=True)
        if ps > 0:
            _read(s, ps, 5)

    total_time = time.time() - t0
    print(f"\n[DONE] Total: {frames} frames in {total_time:.1f}s", flush=True)

    # Cleanup
    print(f"[CLEANUP] Terminating scrcpy...", flush=True)
    srv.terminate()
    try: srv.wait(timeout=3)
    except: srv.kill()
    time.sleep(0.5)

    # Print any remaining stderr
    if stderr_lines:
        print(f"\n[ALL_STDERR] ({len(stderr_lines)} lines):", flush=True)
        for line in stderr_lines:
            print(f"  {line}", flush=True)
    else:
        print(f"[STDERR] (empty)", flush=True)

    subprocess.run(ADB + ["forward", "--remove", f"tcp:{port}"], capture_output=True, timeout=5)
    s.close()
    print(f"[EXIT] Done.", flush=True)

def _read(sock, size, timeout):
    print(f"  [_read] requesting {size} bytes, timeout={timeout}s", flush=True)
    data = b""
    deadline = time.time() + timeout
    while len(data) < size:
        rt = deadline - time.time()
        if rt <= 0:
            print(f"  [_read] TIMEOUT: {len(data)}/{size} bytes", flush=True)
            return None
        r, _, _ = select.select([sock], [], [], min(rt, 1.0))
        if not r: continue
        chunk = sock.recv(size - len(data))
        if not chunk:
            print(f"  [_read] EOF at {len(data)}/{size}", flush=True)
            return None
        data += chunk
    print(f"  [_read] OK: {len(data)} bytes received", flush=True)
    return data

if __name__ == "__main__":
    main()
