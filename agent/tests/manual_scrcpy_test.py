#!/usr/bin/env python3
"""
手动 scrcpy 诊断脚本
直接在服务器上运行, 不经过 asyncio, 逐步打印每个字节

用法:
    python3 tests/manual_scrcpy_test.py
"""
import socket
import struct
import select
import time
import subprocess
import sys
import os
import threading

def log(msg):
    print(f"[{time.strftime('%H:%M:%S.%f')[:12]}] {msg}", flush=True)

def main():
    adb_serial = os.environ.get("ADB_SERIAL", "cloudphone-D69DB9DCB:5555")
    local_port = 27999

    # 1. 杀掉已有 scrcpy 进程
    log("==== 步骤 1: 清理环境 ===")
    subprocess.run(["adb", "-s", adb_serial, "shell", "pkill -f scrcpy.Server"],
                   capture_output=True, timeout=5)
    subprocess.run(["adb", "-s", adb_serial, "forward", "--remove", f"tcp:{local_port}"],
                   capture_output=True, timeout=5)
    time.sleep(1)
    log(f"已清理, ADB serial: {adb_serial}")

    # 2. 设置端口转发
    log(f"==== 步骤 2: 端口转发 tcp:{local_port} -> localabstract:scrcpy ===")
    r = subprocess.run(["adb", "-s", adb_serial, "forward", f"tcp:{local_port}", "localabstract:scrcpy"],
                       capture_output=True, timeout=10)
    if r.returncode != 0:
        log(f"端口转发失败: {r.stderr.decode()}")
        return
    log("端口转发设置成功")

    # 3. 启动 scrcpy server (分离, 读取 stdout+stderr)
    log("==== 步骤 3: 启动 scrcpy server ===")
    cmd = [
        "adb", "-s", adb_serial, "shell",
        "CLASSPATH=/data/local/tmp/scrcpy-server.jar",
        "app_process", "/", "com.genymobile.scrcpy.Server",
        "3.3.4",
        "log_level=verbose",
        "max_size=720",
        "video_bit_rate=2000000",
        "max_fps=10",
        "tunnel_forward=true",
        "send_device_meta=true",
        "send_frame_meta=true",
        "send_dummy_byte=true",
        "audio=false",
        "control=false",
        "cleanup=true",
        "power_off_on_close=false",
        "clipboard_autosync=false",
    ]
    log(f"命令: {' '.join(cmd)}")
    proc = subprocess.Popen(cmd, stdout=subprocess.PIPE, stderr=subprocess.PIPE)
    log(f"scrcpy 进程已启动, PID={proc.pid}")

    # 启动后台线程读取 stderr
    stderr_lines = []
    def read_stderr():
        for line in proc.stderr:
            text = line.decode("utf-8", errors="replace").rstrip()
            if text:
                stderr_lines.append(text)
                log(f"[SERVER:stderr] {text}")
    stderr_thread = threading.Thread(target=read_stderr, daemon=True)
    stderr_thread.start()

    # 4. 等待 server 就绪
    log("==== 步骤 4: 等待 scrcpy server 就绪 ===")
    server_ready = False
    start_wait = time.time()
    while time.time() - start_wait < 15:
        try:
            line = proc.stdout.readline().decode("utf-8", errors="replace").rstrip()
            if line:
                log(f"[SERVER:stdout] {line}")
                if "Device:" in line:
                    server_ready = True
                    log("✓ scrcpy server 已就绪")
                    break
        except Exception:
            break
    if not server_ready:
        log("✗ 等待 server 就绪超时")
        # 检查进程状态
        proc.poll()
        if proc.returncode is not None:
            log(f"进程已退出! returncode={proc.returncode}")
            stderr_out = proc.stderr.read().decode("utf-8", errors="replace")
            if stderr_out:
                log(f"[SERVER:stderr] {stderr_out[:2000]}")
        else:
            log("进程仍在运行, 继续...")
    else:
        log("跳过额外 stdout 读取, 直接连接 socket")

    # 5. 连接到视频 socket
    log(f"\n==== 步骤 5: 连接到 127.0.0.1:{local_port} ===")
    s = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
    s.settimeout(10)
    try:
        s.connect(("127.0.0.1", local_port))
        log(f"✓ 已连接")
    except Exception as e:
        log(f"✗ 连接失败: {e}")
        proc.terminate()
        return

    # 6. 读取协议头 (使用 select 超时)
    log("\n==== 步骤 6: 读取协议头 ===")

    # 6a. 读取 dummy byte (1 byte)
    log("--- 6a: 等待 dummy byte (1 byte) ---")
    r, _, _ = select.select([s], [], [], 10)
    if not r:
        log("✗ 10s 超时: socket 不可读")
        _check_proc(proc)
        s.close()
        return
    data = s.recv(1)
    if not data:
        log("✗ EOF: 连接已关闭")
        _check_proc(proc)
        s.close()
        return
    log(f"✓ dummy byte = 0x{data[0]:02x} (期望 0x00)")

    # 6b. 读取设备名 (64 bytes)
    log("--- 6b: 等待设备名 (64 bytes) ---")
    device_name = _recv_all(s, 64, timeout=10)
    if device_name is None:
        _check_proc(proc)
        s.close()
        return
    name_str = device_name.rstrip(b'\x00').decode('utf-8', errors='ignore')
    log(f"✓ 设备名: {name_str}")

    # 6c. 读取 codec meta (12 bytes)
    log("--- 6c: 等待 codec meta (12 bytes) ---")
    codec_meta = _recv_all(s, 12, timeout=10)
    if codec_meta is None:
        _check_proc(proc)
        s.close()
        return
    codec_id = struct.unpack(">I", codec_meta[0:4])[0]
    width = struct.unpack(">I", codec_meta[4:8])[0]
    height = struct.unpack(">I", codec_meta[8:12])[0]
    codec_str = codec_id.to_bytes(4, 'big').decode('ascii', errors='replace')
    log(f"✓ codec={codec_str} (0x{codec_id:08x}), {width}x{height}")

    # 7. 读取帧循环
    log(f"\n==== 步骤 7: 帧循环 (等待最多 30 秒) ===")
    frame_count = 0
    loop_start = time.time()
    while time.time() - loop_start < 30:
        # 检查进程
        proc.poll()
        if proc.returncode is not None:
            log(f"scrcpy 进程已退出! returncode={proc.returncode}")
            break

        # 用 select 等待数据, 每秒打印状态
        r, _, _ = select.select([s], [], [], 1.0)
        if not r:
            elapsed = time.time() - loop_start
            log(f"[{elapsed:.0f}s] socket 无数据...")
            continue

        # 读取帧头 (12 bytes)
        header = _recv_all(s, 12, timeout=5)
        if header is None:
            log("帧头读取失败, 退出")
            break

        pts_and_flags = struct.unpack(">q", header[0:8])[0]
        packet_size = struct.unpack(">i", header[8:12])[0]
        is_config = bool(pts_and_flags & (1 << 63))
        is_keyframe = bool(pts_and_flags & (1 << 62))
        pts = pts_and_flags & 0x3FFFFFFFFFFFFFFF

        frame_count += 1
        ftype = "CONFIG" if is_config else ("KEYFRAME" if is_keyframe else "P帧")
        log(f"[帧 #{frame_count}] pts={pts}, size={packet_size}, type={ftype}")

        if packet_size <= 0:
            continue

        # 读取帧数据
        frame_data = _recv_all(s, packet_size, timeout=10)
        if frame_data is None:
            log("帧数据读取失败, 退出")
            break

        if frame_count <= 3:
            log(f"  数据前 32 字节: {frame_data[:32].hex()}")

    log(f"\n==== 结果: 共收到 {frame_count} 帧 ===")

    # 读取残余 server 输出
    log("\n==== 残余 server 输出 ===")
    time.sleep(0.5)
    for _ in range(10):
        try:
            line = proc.stderr.readline().decode("utf-8", errors="replace").rstrip()
            if line:
                log(f"[SERVER:stderr] {line}")
        except Exception:
            break

    s.close()
    proc.terminate()
    try:
        proc.wait(timeout=3)
    except Exception:
        proc.kill()
    log("清理完成")


def _recv_all(sock, size, timeout=10):
    """同步读取精确字节数"""
    data = b""
    deadline = time.time() + timeout
    while len(data) < size:
        remaining_time = deadline - time.time()
        if remaining_time <= 0:
            log(f"✗ 超时: 收到 {len(data)}/{size} 字节")
            return None
        r, _, _ = select.select([sock], [], [], min(remaining_time, 1.0))
        if not r:
            continue
        chunk = sock.recv(size - len(data))
        if not chunk:
            log(f"✗ EOF: 收到 {len(data)}/{size} 字节后连接关闭")
            return None
        data += chunk
    return data


def _check_proc(proc):
    proc.poll()
    if proc.returncode is not None:
        log(f"scrcpy 进程已退出! returncode={proc.returncode}")
        stderr_out = proc.stderr.read().decode("utf-8", errors="replace")
        if stderr_out:
            log(f"[SERVER:stderr 全量] {stderr_out[:3000]}")
    else:
        log("scrcpy 进程仍在运行")


if __name__ == "__main__":
    main()
