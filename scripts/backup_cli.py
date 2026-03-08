#!/usr/bin/env python3
"""
云手机备份命令行工具

使用方式：
    # 创建备份（自动上传到 MinIO 并记录到 MongoDB）
    python backup_cli.py create --device dev-001 --name "每日备份"

    # 恢复备份（从 MinIO 下载或本地文件）
    python backup_cli.py restore --id backup-xxx --device dev-002
    python backup_cli.py restore --file ./backups/backup-xxx.tar.zst --device dev-002

    # 列出备份（从数据库查询）
    python backup_cli.py list
    python backup_cli.py list --device dev-001

    # 删除备份（同时删除 MinIO 文件和数据库记录）
    python backup_cli.py delete --id backup-xxx

    # 手动上传/下载
    python backup_cli.py upload --file ./backups/backup-xxx.tar.zst
    python backup_cli.py download --id backup-xxx

特点：
    - 简单：单文件，包含镜像和数据
    - 可靠：暂停容器后备份，数据一致性
    - 跨Agent：可在任意机器上恢复
    - 脱机可用：无需网络即可恢复
    - 云存储：MinIO 存储 + MongoDB 元数据
"""

import asyncio
import argparse
import json
import os
import shutil
import subprocess
import sys
import tempfile
from datetime import datetime
from pathlib import Path
from dataclasses import dataclass, asdict
from typing import Optional, List
from bson import ObjectId


# ==================== 配置 ====================

DATA_DIR = Path("./data")
BACKUP_DIR = Path("./backups")
ZSTD_LEVEL = 3
ZSTD_THREADS = 4

# MinIO 配置
MINIO_ENDPOINT = os.getenv("MINIO_ENDPOINT", "localhost:9000")
MINIO_ACCESS_KEY = os.getenv("MINIO_ACCESS_KEY", "minioadmin")
MINIO_SECRET_KEY = os.getenv("MINIO_SECRET_KEY", "minioadmin")
MINIO_BUCKET = os.getenv("MINIO_BUCKET", "cloudphone-backups")
MINIO_SECURE = os.getenv("MINIO_SECURE", "false").lower() == "true"

# MongoDB 配置
MONGO_URI = os.getenv("MONGO_URI", "mongodb://localhost:27017")
MONGO_DB = os.getenv("MONGO_DB", "cloudphone")


# ==================== 数据类 ====================

@dataclass
class BackupMeta:
    """备份元数据"""
    backup_id: str
    device_id: str
    name: str
    android_version: str = "12"
    width: int = 1080
    height: int = 2340
    dpi: int = 443
    fps: int = 60
    size_mb: float = 0.0
    original_size_mb: float = 0.0
    created_at: str = ""

    # MinIO 存储信息
    minio_bucket: str = ""
    minio_key: str = ""  # backups/backup-xxx.tar.zst
    minio_etag: str = ""  # 用于校验

    # 状态
    status: str = "creating"  # creating, uploading, completed, failed, deleted

    def to_json(self) -> str:
        return json.dumps(asdict(self), indent=2, ensure_ascii=False)

    def to_dict(self) -> dict:
        return asdict(self)

    @classmethod
    def from_dict(cls, data: dict) -> 'BackupMeta':
        return cls(**{k: v for k, v in data.items() if k in cls.__dataclass_fields__})


# ==================== 存储客户端 ====================

class MinIOClient:
    """MinIO 存储客户端"""

    def __init__(self):
        self._client = None

    @property
    def client(self):
        if self._client is None:
            try:
                from minio import Minio
                self._client = Minio(
                    MINIO_ENDPOINT,
                    access_key=MINIO_ACCESS_KEY,
                    secret_key=MINIO_SECRET_KEY,
                    secure=MINIO_SECURE
                )
            except ImportError:
                raise RuntimeError("需要安装 minio: pip install minio")
        return self._client

    def ensure_bucket(self):
        """确保 bucket 存在"""
        if not self.client.bucket_exists(MINIO_BUCKET):
            self.client.make_bucket(MINIO_BUCKET)

    def upload(self, local_path: str, object_key: str) -> dict:
        """上传文件，返回 {etag, size}"""
        self.ensure_bucket()
        result = self.client.fput_object(
            MINIO_BUCKET,
            object_key,
            local_path,
            metadata={"backup-id": object_key.split("/")[-1].replace(".tar.zst", "")}
        )
        return {
            "etag": result.etag,
            "object_name": result.object_name,
            "size": os.path.getsize(local_path)
        }

    def download(self, object_key: str, local_path: str):
        """下载文件"""
        self.client.fget_object(MINIO_BUCKET, object_key, local_path)

    def delete(self, object_key: str):
        """删除文件"""
        self.client.remove_object(MINIO_BUCKET, object_key)

    def stat(self, object_key: str) -> dict:
        """获取文件信息"""
        stat = self.client.stat_object(MINIO_BUCKET, object_key)
        return {
            "size": stat.size,
            "etag": stat.etag,
            "last_modified": stat.last_modified
        }


class MongoDBClient:
    """MongoDB 客户端"""

    def __init__(self):
        self._client = None
        self._db = None
        self._collection = None

    @property
    def collection(self):
        if self._collection is None:
            try:
                from pymongo import MongoClient
                self._client = MongoClient(MONGO_URI)
                self._db = self._client[MONGO_DB]
                self._collection = self._db["backups"]
                # 创建索引
                self._collection.create_index("backup_id", unique=True)
                self._collection.create_index("device_id")
                self._collection.create_index("created_at")
            except ImportError:
                raise RuntimeError("需要安装 pymongo: pip install pymongo")
        return self._collection

    def insert(self, meta: BackupMeta) -> str:
        """插入备份记录，返回文档 ID"""
        doc = meta.to_dict()
        doc["created_at_dt"] = datetime.fromisoformat(meta.created_at) if meta.created_at else datetime.now()
        result = self.collection.insert_one(doc)
        return str(result.inserted_id)

    def update(self, backup_id: str, updates: dict):
        """更新备份记录"""
        self.collection.update_one(
            {"backup_id": backup_id},
            {"$set": updates}
        )

    def find_by_id(self, backup_id: str) -> Optional[dict]:
        """根据 backup_id 查找"""
        return self.collection.find_one({"backup_id": backup_id})

    def find_by_device(self, device_id: str, limit: int = 100) -> List[dict]:
        """根据 device_id 查找所有备份"""
        return list(self.collection.find(
            {"device_id": device_id, "status": {"$ne": "deleted"}},
            limit=limit,
            sort=[("created_at_dt", -1)]
        ))

    def list_all(self, limit: int = 100) -> List[dict]:
        """列出所有备份"""
        return list(self.collection.find(
            {"status": {"$ne": "deleted"}},
            limit=limit,
            sort=[("created_at_dt", -1)]
        ))

    def delete(self, backup_id: str) -> bool:
        """软删除备份记录"""
        result = self.collection.update_one(
            {"backup_id": backup_id},
            {"$set": {"status": "deleted", "deleted_at": datetime.now().isoformat()}}
        )
        return result.modified_count > 0

    def hard_delete(self, backup_id: str) -> bool:
        """物理删除备份记录"""
        result = self.collection.delete_one({"backup_id": backup_id})
        return result.deleted_count > 0


# 全局客户端实例
minio_client = MinIOClient()
mongo_client = MongoDBClient()


# ==================== 核心功能 ====================

async def run(cmd: list, capture: bool = False, ignore_error: bool = False) -> str:
    """执行命令"""
    proc = await asyncio.create_subprocess_exec(
        *cmd,
        stdout=asyncio.subprocess.PIPE if capture else asyncio.subprocess.DEVNULL,
        stderr=asyncio.subprocess.PIPE
    )
    stdout, stderr = await proc.communicate()

    if proc.returncode != 0 and not ignore_error:
        print(f"❌ 命令失败: {' '.join(cmd)}")
        print(f"   错误: {stderr.decode()}")
        raise Exception(f"命令失败: {stderr.decode()}")

    return stdout.decode() if capture else ""


def get_container_id(device_id: str) -> Optional[str]:
    """获取容器 ID"""
    result = subprocess.run(
        ["docker", "ps", "-q", "-f", f"name=device-{device_id}"],
        capture_output=True, text=True
    )
    return result.stdout.strip() or None


def get_container_name(device_id: str) -> str:
    """获取容器名称"""
    return f"device-{device_id}"


async def create_backup(device_id: str, name: str, output_path: str = None, skip_upload: bool = False) -> dict:
    """创建备份

    Args:
        device_id: 设备ID
        name: 备份名称
        output_path: 输出路径（可选）
        skip_upload: 是否跳过上传到 MinIO
    """

    # 检查容器
    container_id = get_container_id(device_id)
    if not container_id:
        # 尝试通过名称查找
        container_name = get_container_name(device_id)
        result = subprocess.run(
            ["docker", "ps", "-q", "-f", f"name={container_name}"],
            capture_output=True, text=True
        )
        container_id = result.stdout.strip()

    if not container_id:
        print(f"❌ 找不到设备: {device_id}")
        return None

    backup_id = f"backup-{datetime.now().strftime('%Y%m%d%H%M%S')}"
    minio_key = f"backups/{backup_id}.tar.zst"

    if not output_path:
        BACKUP_DIR.mkdir(exist_ok=True)
        output_path = BACKUP_DIR / f"{backup_id}.tar.zst"

    print(f"\n📦 开始备份: {backup_id}")
    print(f"   设备: {device_id}")
    print(f"   容器: {container_id[:12]}")

    # 初始化元数据
    meta = BackupMeta(
        backup_id=backup_id,
        device_id=device_id,
        name=name or f"备份 {datetime.now().strftime('%Y-%m-%d %H:%M')}",
        created_at=datetime.now().isoformat(),
        minio_bucket=MINIO_BUCKET,
        minio_key=minio_key,
        status="creating"
    )

    # 先在数据库创建记录（状态为 creating）
    try:
        doc_id = mongo_client.insert(meta)
        print(f"   📝 数据库记录已创建: {doc_id}")
    except Exception as e:
        print(f"   ⚠️  数据库记录创建失败: {e}")

    with tempfile.TemporaryDirectory() as tmp_dir:
        tmp = Path(tmp_dir)
        work_dir = tmp / "backup"
        work_dir.mkdir()

        # 1. 暂停容器
        print("   ⏸️  暂停容器...")
        await run(["docker", "pause", container_id])

        try:
            # 2. 导出镜像
            print("   📤 导出镜像...")
            image_tag = f"cloudphone-backup:{backup_id}"
            await run(["docker", "commit", container_id, image_tag])
            await run(["docker", "save", "-o", str(work_dir / "image.tar"), image_tag])
            await run(["docker", "rmi", image_tag], ignore_error=True)

            # 3. 复制数据卷
            print("   📁 复制数据卷...")
            volume_src = DATA_DIR / device_id
            volume_dst = work_dir / "data"

            if volume_src.exists():
                shutil.copytree(volume_src, volume_dst)
            else:
                # 数据在容器内
                os.makedirs(volume_dst, exist_ok=True)
                await run(["docker", "cp", f"{container_id}:/data/.", str(volume_dst)])

            # 4. 生成元数据
            print("   📝 生成元数据...")
            meta = BackupMeta(
                backup_id=backup_id,
                device_id=device_id,
                name=name or f"备份 {datetime.now().strftime('%Y-%m-%d %H:%M')}",
                created_at=datetime.now().isoformat()
            )
            (work_dir / "meta.json").write_text(meta.to_json())

            # 5. 打包压缩
            print("   🗜️  压缩打包...")
            tar_path = tmp / "backup.tar"
            with subprocess.Popen(
                ["tar", "cf", "-", "-C", str(work_dir), "."],
                stdout=subprocess.PIPE
            ) as tar_proc:
                with open(output_path, "wb") as f:
                    zstd_proc = subprocess.Popen(
                        ["zstd", f"-{ZSTD_LEVEL}", f"-T{ZSTD_THREADS}", "-c"],
                        stdin=tar_proc.stdout,
                        stdout=f
                    )
                    zstd_proc.wait()
                tar_proc.wait()

            size_mb = round(os.path.getsize(output_path) / (1024 * 1024), 2)
            meta.size_mb = size_mb

        finally:
            # 6. 恢复容器
            print("   ▶️  恢复容器...")
            await run(["docker", "unpause", container_id])

        # 7. 上传到 MinIO
        if not skip_upload:
            try:
                print("   ☁️  上传到 MinIO...")
                mongo_client.update(backup_id, {"status": "uploading"})

                upload_result = minio_client.upload(str(output_path), minio_key)
                meta.minio_etag = upload_result["etag"]
                meta.status = "completed"

                print(f"   ✅ 上传完成: {MINIO_BUCKET}/{minio_key}")
            except Exception as e:
                print(f"   ⚠️  上传失败: {e}")
                meta.status = "upload_failed"
                mongo_client.update(backup_id, {
                    "status": "upload_failed",
                    "upload_error": str(e)
                })
        else:
            meta.status = "completed"

        # 8. 更新数据库记录
        mongo_client.update(backup_id, meta.to_dict())

        print(f"\n✅ 备份完成!")
        print(f"   ID: {backup_id}")
        print(f"   文件: {output_path}")
        print(f"   大小: {size_mb} MB")
        print(f"   MinIO: {MINIO_BUCKET}/{minio_key}")
        print(f"   状态: {meta.status}")

        return {
            "backup_id": backup_id,
            "path": str(output_path),
            "size_mb": size_mb,
            "minio_key": minio_key,
            "minio_etag": meta.minio_etag,
            "meta": meta.to_dict()
        }


async def restore_backup(backup_path: str = None, backup_id: str = None, new_device_id: str = None) -> dict:
    """恢复备份

    Args:
        backup_path: 本地备份文件路径（与 backup_id 二选一）
        backup_id: 备份ID（从 MinIO 下载）
        new_device_id: 新设备ID
    """

    # 参数校验
    if not backup_path and not backup_id:
        print("❌ 需要指定 backup_path 或 backup_id")
        return None

    if not new_device_id:
        print("❌ 需要指定新设备ID")
        return None

    # 如果指定 backup_id，从 MinIO 下载
    if backup_id and not backup_path:
        print(f"\n📥 从 MinIO 下载备份: {backup_id}")

        # 从数据库获取元数据
        db_meta = mongo_client.find_by_id(backup_id)
        if db_meta:
            print(f"   备份名称: {db_meta.get('name', 'N/A')}")
            print(f"   创建时间: {db_meta.get('created_at', 'N/A')}")
            print(f"   大小: {db_meta.get('size_mb', 'N/A')} MB")

        # 下载到本地
        BACKUP_DIR.mkdir(exist_ok=True)
        backup_path = BACKUP_DIR / f"{backup_id}.tar.zst"
        minio_key = f"backups/{backup_id}.tar.zst"

        try:
            minio_client.download(minio_key, str(backup_path))
            print(f"   ✅ 下载完成: {backup_path}")
        except Exception as e:
            print(f"   ❌ 下载失败: {e}")
            return None

    backup_path = Path(backup_path)
    if not backup_path.exists():
        print(f"❌ 备份文件不存在: {backup_path}")
        return None

    print(f"\n📥 开始恢复备份")
    print(f"   文件: {backup_path}")
    print(f"   目标设备: {new_device_id}")

    with tempfile.TemporaryDirectory() as tmp_dir:
        tmp = Path(tmp_dir)

        # 1. 解压
        print("   🗜️  解压...")
        tar_path = tmp / "backup.tar"
        with open(tar_path, "wb") as f:
            subprocess.run(
                ["zstd", "-d", "-c", str(backup_path)],
                stdout=f,
                check=True
            )

        # 2. 解包
        print("   📦 解包...")
        work_dir = tmp / "backup"
        work_dir.mkdir()
        subprocess.run(
            ["tar", "xf", str(tar_path), "-C", str(work_dir)],
            check=True
        )

        # 3. 读取元数据
        meta_file = work_dir / "meta.json"
        if meta_file.exists():
            meta = json.loads(meta_file.read_text())
            print(f"   备份信息: {meta.get('name', 'N/A')}")
            print(f"   创建时间: {meta.get('created_at', 'N/A')}")

        # 4. 加载镜像
        print("   📥 加载镜像...")
        result = await run(["docker", "load", "-i", str(work_dir / "image.tar")], capture=True)

        # 解析镜像名
        image_name = None
        for line in result.split('\n'):
            if "Loaded image:" in line:
                image_name = line.split(":", 1)[1].strip()
                break

        if not image_name:
            print("❌ 无法解析镜像名称")
            return None

        # 5. 创建容器
        print("   🐳 创建容器...")
        container_name = get_container_name(new_device_id)
        volume_dir = DATA_DIR / new_device_id
        volume_dir.mkdir(parents=True, exist_ok=True)

        # 删除同名容器
        await run(["docker", "rm", "-f", container_name], ignore_error=True)

        # 创建容器
        container_id = await run([
            "docker", "create",
            "--name", container_name,
            "--privileged",
            "--restart", "unless-stopped",
            "-p", "5555",
            "-v", f"{volume_dir}:/data",
            image_name,
            "androidboot.redroid_width=1080",
            "androidboot.redroid_height=2340",
            "androidboot.redroid_dpi=443",
            "androidboot.redroid_fps=60",
            "ro.adb.secure=0",
            "service.adb.tcp.port=5555",
        ], capture=True)
        container_id = container_id.strip()

        # 6. 恢复数据卷
        print("   📁 恢复数据卷...")
        backup_data = work_dir / "data"
        if backup_data.exists():
            # 清空目标目录
            for item in volume_dir.iterdir():
                if item.is_dir():
                    shutil.rmtree(item)
                else:
                    item.unlink()

            # 复制数据
            for item in backup_data.iterdir():
                src = item
                dst = volume_dir / item.name
                if src.is_dir():
                    shutil.copytree(src, dst)
                else:
                    shutil.copy2(src, dst)

        # 7. 启动容器
        print("   ▶️  启动容器...")
        await run(["docker", "start", container_id])
        await asyncio.sleep(5)

        # 8. 获取端口
        port_result = await run(
            ["docker", "port", container_id, "5555/tcp"],
            capture=True
        )
        adb_port = 5555
        if ":" in port_result:
            adb_port = int(port_result.strip().split(":")[-1])

        print(f"\n✅ 恢复完成!")
        print(f"   设备ID: {new_device_id}")
        print(f"   容器: {container_id[:12]}")
        print(f"   ADB端口: {adb_port}")
        print(f"\n连接命令: adb connect 127.0.0.1:{adb_port}")

        return {
            "device_id": new_device_id,
            "container_id": container_id,
            "container_name": container_name,
            "adb_port": adb_port
        }


def list_backups():
    """列出备份"""
    if not BACKUP_DIR.exists():
        print("没有备份")
        return

    backups = list(BACKUP_DIR.glob("*.tar.zst"))
    if not backups:
        print("没有备份")
        return

    print(f"\n📋 找到 {len(backups)} 个备份:\n")
    print(f"{'文件名':<45} {'大小':>12}")
    print("-" * 60)

    for f in sorted(backups, reverse=True):
        size_mb = f.stat().st_size / (1024 * 1024)
        print(f"{f.name:<45} {size_mb:>10.1f} MB")


async def upload_to_s3(backup_path: str, bucket: str = "cloudphone-backups"):
    """上传备份到 S3"""
    try:
        import boto3
    except ImportError:
        print("❌ 需要安装 boto3: pip install boto3")
        return

    backup_path = Path(backup_path)
    if not backup_path.exists():
        print(f"❌ 备份文件不存在: {backup_path}")
        return

    s3 = boto3.client('s3')
    backup_id = backup_path.stem.replace(".tar", "")
    s3_key = f"backups/{backup_id}.tar.zst"

    print(f"\n📤 上传到 S3...")
    print(f"   文件: {backup_path}")
    print(f"   目标: s3://{bucket}/{s3_key}")

    s3.upload_file(str(backup_path), bucket, s3_key)

    print(f"\n✅ 上传完成!")


async def download_from_s3(backup_id: str, bucket: str = "cloudphone-backups"):
    """从 S3 下载备份"""
    try:
        import boto3
    except ImportError:
        print("❌ 需要安装 boto3: pip install boto3")
        return

    s3 = boto3.client('s3')
    s3_key = f"backups/{backup_id}.tar.zst"
    local_path = BACKUP_DIR / f"{backup_id}.tar.zst"
    BACKUP_DIR.mkdir(exist_ok=True)

    print(f"\n📥 从 S3 下载...")
    print(f"   源: s3://{bucket}/{s3_key}")
    print(f"   目标: {local_path}")

    s3.download_file(bucket, s3_key, str(local_path))

    print(f"\n✅ 下载完成!")
    print(f"   文件: {local_path}")


# ==================== CLI 入口 ====================

def main():
    parser = argparse.ArgumentParser(
        description="云手机备份工具 - 简单、可靠、跨Agent、脱机可用",
        formatter_class=argparse.RawDescriptionHelpFormatter,
        epilog="""
示例:
  # 创建备份
  python backup_cli.py create -d dev-001 -n "每日备份"

  # 恢复备份（可在另一台机器上）
  python backup_cli.py restore -f ./backups/backup-xxx.tar.zst -d dev-002

  # 列出备份
  python backup_cli.py list

  # 上传到 S3
  python backup_cli.py upload -f ./backups/backup-xxx.tar.zst

  # 从 S3 下载
  python backup_cli.py download --id backup-xxx
        """
    )

    subparsers = parser.add_subparsers(dest="command", help="命令")

    # create
    p_create = subparsers.add_parser("create", help="创建备份")
    p_create.add_argument("-d", "--device", required=True, help="设备ID")
    p_create.add_argument("-n", "--name", default="", help="备份名称")
    p_create.add_argument("-o", "--output", help="输出路径")
    p_create.set_defaults(func=lambda a: asyncio.run(create_backup(a.device, a.name, a.output)))

    # restore
    p_restore = subparsers.add_parser("restore", help="恢复备份")
    p_restore.add_argument("-f", "--file", required=True, help="备份文件")
    p_restore.add_argument("-d", "--device", required=True, help="新设备ID")
    p_restore.set_defaults(func=lambda a: asyncio.run(restore_backup(a.file, a.device)))

    # list
    p_list = subparsers.add_parser("list", help="列出备份")
    p_list.set_defaults(func=lambda a: list_backups())

    # upload
    p_upload = subparsers.add_parser("upload", help="上传到 S3")
    p_upload.add_argument("-f", "--file", required=True, help="备份文件")
    p_upload.add_argument("--bucket", default="cloudphone-backups", help="S3 桶名")
    p_upload.set_defaults(func=lambda a: asyncio.run(upload_to_s3(a.file, a.bucket)))

    # download
    p_download = subparsers.add_parser("download", help="从 S3 下载")
    p_download.add_argument("--id", required=True, help="备份ID")
    p_download.add_argument("--bucket", default="cloudphone-backups", help="S3 桶名")
    p_download.set_defaults(func=lambda a: asyncio.run(download_from_s3(a.id, a.bucket)))

    args = parser.parse_args()

    if args.command:
        args.func(args)
    else:
        parser.print_help()


if __name__ == "__main__":
    main()
