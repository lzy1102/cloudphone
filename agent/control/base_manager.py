from typing import Optional


class BaseManager:
    def __init__(self, device_manager):
        self._dm = device_manager

    def _get_adb_client(self):
        from container.adb_client import get_adb_client
        return get_adb_client()

    async def _get_serial(self, device_id: str) -> Optional[str]:
        device = self._dm._devices.get(device_id)
        if not device:
            return None
        port = device.adb_port
        if not port:
            return None

        adb_client = self._get_adb_client()
        host = "host.docker.internal"
        connected = await adb_client.connect(host, port)
        if not connected:
            host = "localhost"
            connected = await adb_client.connect(host, port)
            if not connected:
                return None
        return f"{host}:{port}"
