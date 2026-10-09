"""
ADB 密钥认证管理。

背景：redroid 以 ro.adb.secure=1 启动，adbd 只接受 /data/misc/adb/adb_keys
里列出的公钥，没有密钥谁都连不上（含本 Agent）。新设备不再是裸奔的 ADB。

密钥bootstrap 走 `docker exec`（容器内 root shell，不依赖 ADB 通道）：
1. Agent 自己的密钥对保存在 /data/adb/adbkey（agent_data 卷，重启不丢）；
   若 adb 已自动生成过（~/.android/adbkey），直接沿用。
2. 设备启动、ADB 等待之前，先把 Agent 公钥 (+ 建设备时传的用户公钥)
   写入设备的 /data/misc/adb/adb_keys，并重启 adbd 生效。
3. 用户后续增删密钥走同样路径（NATS adb.keys.* 命令）。
"""
import asyncio
import os
from typing import List, Optional

from loguru import logger

ADB_KEYS_PATH = "/data/misc/adb/adb_keys"
AGENT_KEY_DIR = "/data/adb"
AGENT_KEY_PATH = os.path.join(AGENT_KEY_DIR, "adbkey")


def _adb_home_keypair() -> tuple:
    """adb 默认密钥位置（~/.android/adbkey）"""
    home = os.environ.get("HOME", "/root")
    priv = os.path.join(home, ".android", "adbkey")
    return priv, priv + ".pub"


def ensure_agent_keypair() -> tuple:
    """
    确保 Agent 有可用的 adb 密钥对，返回 (private_path, public_key_text)。

    优先沿用 adb 已有的（server/client 共用同一份，避免多套密钥打架），
    没有才 adb keygen 新建。文件放 agent_data 卷，重启不丢。
    """
    candidates = []
    home_priv, home_pub = _adb_home_keypair()
    if os.path.exists(home_priv) and os.path.exists(home_pub):
        candidates.append((home_priv, home_pub))
    candidates.append((AGENT_KEY_PATH, AGENT_KEY_PATH + ".pub"))

    for priv, pub in candidates:
        if os.path.exists(priv) and os.path.exists(pub):
            with open(pub, "r", encoding="utf-8") as f:
                text = f.read().strip()
            if text:
                logger.info(f"Using existing agent adb key: {priv}")
                return priv, text

    os.makedirs(AGENT_KEY_DIR, exist_ok=True)
    proc = _run_blocking(["adb", "keygen", AGENT_KEY_PATH])
    if proc != 0 or not os.path.exists(AGENT_KEY_PATH + ".pub"):
        raise RuntimeError("Failed to generate agent adb keypair")
    # 让 adb 默认位置也指向同一份（server 和 client 都认它）
    os.makedirs(os.path.dirname(home_priv), exist_ok=True)
    for src, dst in ((AGENT_KEY_PATH, home_priv),
                     (AGENT_KEY_PATH + ".pub", home_pub)):
        try:
            if os.path.abspath(src) != os.path.abspath(dst):
                with open(src, "rb") as fin, open(dst, "wb") as fout:
                    fout.write(fin.read())
        except OSError as e:
            logger.warning(f"Copy adb key failed: {e}")
    with open(AGENT_KEY_PATH + ".pub", "r", encoding="utf-8") as f:
        text = f.read().strip()
    logger.info(f"Generated agent adb key: {AGENT_KEY_PATH}")
    return AGENT_KEY_PATH, text


def _run_blocking(cmd: List[str]) -> int:
    import subprocess

    try:
        return subprocess.run(
            cmd, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
            timeout=60,
        ).returncode
    except Exception as e:
        logger.warning(f"Command failed: {cmd}: {e}")
        return 1


def normalize_pubkey(text: str) -> Optional[str]:
    """校验并归一化用户粘贴的公钥，只收新版 adb 的裸 base64 格式。

    OpenSSH ssh-rsa 前缀的不要收：实测这版 redroid adbd 解析不了
    （log 报 Invalid base64 key ssh-rsa），存了也连不上。
    用户侧一律推荐用页面的「生成一对钥匙」（格式保证兼容）。
    """
    text = (text or "").strip().replace("\r", "").replace("\n", " ")
    text = " ".join(text.split())
    if not text:
        return None
    parts = text.split(" ")
    # 找出最长的 base64 段当 key data
    best, best_len = "", 0
    for p in parts:
        if len(p) >= 100 and all(ch.isalnum() or ch in "+/=" for ch in p):
            if len(p) > best_len:
                best, best_len = p, len(p)
    if not best:
        return None
    if best.startswith("AAAAB3Nza"):
        # OpenSSH armor：这版 adbd 解析不了，拒掉并提示用生成
        return None
    # 裸 base64：只存本身（adbd 解析器对多余字段敏感，不带注释）
    return best


async def generate_user_keypair() -> tuple:
    """用 Agent 自带的 adb 生成一对钥匙（格式保证和 adbd 兼容），返回 (private, public)。"""
    import tempfile

    tmpdir = tempfile.mkdtemp(prefix="adbkeygen-")
    priv = os.path.join(tmpdir, "adbkey")
    proc = await asyncio.create_subprocess_exec(
        "adb", "keygen", priv,
        stdout=asyncio.subprocess.PIPE,
        stderr=asyncio.subprocess.PIPE,
    )
    try:
        await asyncio.wait_for(proc.communicate(), timeout=60)
    except asyncio.TimeoutError:
        proc.kill()
        raise RuntimeError("adb keygen timed out")
    if proc.returncode != 0 or not os.path.exists(priv + ".pub"):
        raise RuntimeError("adb keygen failed")
    with open(priv, "r", encoding="utf-8") as f:
        private_text = f.read()
    with open(priv + ".pub", "r", encoding="utf-8") as f:
        public_text = f.read().strip()
    return private_text, public_text


def fingerprint(pubkey_line: str) -> str:
    """展示用指纹：注释 + data 首尾各 8 字符"""
    parts = pubkey_line.strip().split(" ")
    if len(parts) < 2:
        return pubkey_line[:24]
    data, comment = parts[1], (parts[2] if len(parts) > 2 else "")
    short = f"{data[:8]}...{data[-8:]}" if len(data) > 20 else data
    return f"{comment} ({short})" if comment else short


async def _docker_exec(container: str, *args: str) -> tuple:
    proc = await asyncio.create_subprocess_exec(
        "docker", "exec", container, *args,
        stdout=asyncio.subprocess.PIPE,
        stderr=asyncio.subprocess.PIPE,
    )
    stdout, stderr = await proc.communicate()
    return (
        proc.returncode,
        stdout.decode(errors="replace"),
        stderr.decode(errors="replace"),
    )


async def read_device_keys(container_id: str) -> List[str]:
    """读设备上的已授权公钥列表（空表示未开放给任何用户）"""
    rc, out, _ = await _docker_exec(
        container_id, "cat", ADB_KEYS_PATH,
    )
    if rc != 0:
        return []
    keys = []
    for line in out.splitlines():
        line = line.strip()
        if line and not line.startswith("#"):
            keys.append(line)
    # Agent 自己的钥匙不展示给用户
    try:
        _, agent_pub = ensure_agent_keypair()
        agent_data = agent_pub.split(" ")[1] if agent_pub else ""
    except Exception:
        agent_data = ""
    return [k for k in keys if agent_data not in k]


async def write_device_keys(container_id: str, keys: List[str]) -> None:
    """
    全量覆盖设备的授权公钥（调用方负责把 Agent 公钥加进去）。
    写完重启 adbd 生效（init 会拉起来；ADB 会话会断一次重连）。
    """
    await _docker_exec(container_id, "mkdir", "-p", "/data/misc/adb")
    # 用 printf 逐行追加，避免 shell 引号地狱
    await _docker_exec(container_id, "rm", "-f", ADB_KEYS_PATH)
    for key in keys:
        if not key.strip():
            continue
        rc, _, err = await _docker_exec(
            container_id, "sh", "-c", f"echo '{key.strip()}' >> {ADB_KEYS_PATH}",
        )
        if rc != 0:
            raise RuntimeError(f"Write adb_keys failed: {err}")
    await _docker_exec(container_id, "chmod", "640", ADB_KEYS_PATH)
    # 重启 adbd 使密钥生效
    rc, out, _ = await _docker_exec(container_id, "sh", "-c", "pidof adbd")
    if rc == 0 and out.strip():
        for pid in out.strip().split():
            await _docker_exec(container_id, "kill", pid.strip())
        logger.info(f"adbd restarted in {container_id[:12]} to reload keys")
    else:
        logger.warning("adbd pid not found, keys take effect on next adbd start")


async def install_boot_keys(container_id: str, user_keys: Optional[List[str]]) -> List[str]:
    """
    开机前安装密钥：Agent 公钥必装（否则自己都连不上），再加用户给的。
    返回最终写入的密钥列表。
    """
    _, agent_pub = ensure_agent_keypair()
    final_keys = [agent_pub]
    for k in user_keys or []:
        norm = normalize_pubkey(k)
        if norm and norm not in final_keys:
            final_keys.append(norm)
    # 去重（按 key data）
    seen, deduped = set(), []
    for k in final_keys:
        data = k.split(" ")[1] if len(k.split(" ")) > 1 else k
        if data not in seen:
            seen.add(data)
            deduped.append(k)
    await write_device_keys(container_id, deduped)
    return deduped
