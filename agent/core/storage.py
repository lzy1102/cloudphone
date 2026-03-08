"""
对象存储管理 (MinIO)
"""
import io
from datetime import timedelta
from typing import Optional

from minio import Minio
from minio.error import S3Error

from core.config import get_settings
from loguru import logger


class Storage:
    """MinIO 对象存储"""

    _instance: Optional["Storage"] = None
    _client: Optional[Minio] = None

    def __new__(cls) -> "Storage":
        if cls._instance is None:
            cls._instance = super().__new__(cls)
        return cls._instance

    def connect(self) -> None:
        """连接 MinIO"""
        if self._client is not None:
            return

        settings = get_settings()
        self._client = Minio(
            settings.minio.endpoint,
            access_key=settings.minio.access_key,
            secret_key=settings.minio.secret_key,
            secure=settings.minio.secure,
            region=settings.minio.region,
        )

        # 确保桶存在
        self._ensure_buckets()

        logger.info(f"Connected to MinIO: {settings.minio.endpoint}")

    def disconnect(self) -> None:
        """断开连接"""
        self._client = None

    def _ensure_buckets(self) -> None:
        """确保桶存在"""
        settings = get_settings()
        # 使用配置的 bucket
        bucket = settings.minio.bucket
        try:
            if not self._client.bucket_exists(bucket):
                self._client.make_bucket(bucket)
                logger.info(f"Created bucket: {bucket}")
        except S3Error as e:
            logger.error(f"Failed to create bucket {bucket}: {e}")

    @property
    def client(self) -> Minio:
        """获取客户端"""
        if self._client is None:
            raise RuntimeError("MinIO not connected")
        return self._client

    # 上传操作
    def upload_file(
        self,
        bucket: str,
        object_name: str,
        file_path: str,
        content_type: Optional[str] = None,
    ) -> str:
        """上传文件"""
        self._client.fput_object(bucket, object_name, file_path, content_type=content_type)
        return object_name

    def upload_data(
        self,
        bucket: str,
        object_name: str,
        data: bytes,
        length: int,
        content_type: Optional[str] = None,
    ) -> str:
        """上传数据"""
        self._client.put_object(
            bucket,
            object_name,
            io.BytesIO(data),
            length,
            content_type=content_type,
        )
        return object_name

    def upload_stream(
        self,
        bucket: str,
        object_name: str,
        stream: io.IOBase,
        length: int,
        content_type: Optional[str] = None,
    ) -> str:
        """上传流"""
        self._client.put_object(bucket, object_name, stream, length, content_type=content_type)
        return object_name

    # 下载操作
    def download_file(self, bucket: str, object_name: str, file_path: str) -> None:
        """下载文件"""
        self._client.fget_object(bucket, object_name, file_path)

    def download_data(self, bucket: str, object_name: str) -> bytes:
        """下载数据"""
        response = self._client.get_object(bucket, object_name)
        try:
            return response.read()
        finally:
            response.close()
            response.release_conn()

    def get_stream(self, bucket: str, object_name: str) -> io.IOBase:
        """获取流"""
        response = self._client.get_object(bucket, object_name)
        return response

    # 删除操作
    def delete_object(self, bucket: str, object_name: str) -> None:
        """删除对象"""
        self._client.remove_object(bucket, object_name)

    def delete_objects(self, bucket: str, object_names: list) -> None:
        """批量删除对象"""
        for name in object_names:
            self._client.remove_object(bucket, name)

    # 获取预签名 URL
    def get_presigned_url(
        self,
        bucket: str,
        object_name: str,
        expires: timedelta = timedelta(hours=1),
    ) -> str:
        """获取预签名 URL"""
        return self._client.presigned_get_object(bucket, object_name, expires=expires)

    def get_presigned_put_url(
        self,
        bucket: str,
        object_name: str,
        expires: timedelta = timedelta(hours=1),
    ) -> str:
        """获取预签名上传 URL"""
        return self._client.presigned_put_object(bucket, object_name, expires=expires)

    # 对象信息
    def stat_object(self, bucket: str, object_name: str) -> dict:
        """获取对象信息"""
        stat = self._client.stat_object(bucket, object_name)
        return {
            "size": stat.size,
            "content_type": stat.content_type,
            "last_modified": stat.last_modified,
            "etag": stat.etag,
        }

    def object_exists(self, bucket: str, object_name: str) -> bool:
        """检查对象是否存在"""
        try:
            self._client.stat_object(bucket, object_name)
            return True
        except S3Error:
            return False

    # 列出对象
    def list_objects(self, bucket: str, prefix: str = "", recursive: bool = True) -> list:
        """列出对象"""
        objects = self._client.list_objects(bucket, prefix=prefix, recursive=recursive)
        return [
            {
                "name": obj.object_name,
                "size": obj.size,
                "last_modified": obj.last_modified,
                "etag": obj.etag,
            }
            for obj in objects
        ]


# 全局实例
storage = Storage()


def get_storage() -> Storage:
    """获取存储实例"""
    return storage
