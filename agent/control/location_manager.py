from loguru import logger

from core.input_validator import validate_latitude, validate_longitude


class LocationManager:
    def __init__(self, device_manager):
        self._dm = device_manager

    def _get_adb_client(self):
        from container.adb_client import get_adb_client
        return get_adb_client()

    async def _get_serial(self, device_id: str):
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

    async def mock_location(self, device_id: str, latitude: float, longitude: float) -> bool:
        if not validate_latitude(latitude) or not validate_longitude(longitude):
            logger.warning(f"mock_location: invalid coordinates: lat={latitude}, lng={longitude}")
            return False

        serial = await self._get_serial(device_id)
        if not serial:
            return False

        adb_client = self._get_adb_client()

        try:
            exit_code, _ = await adb_client.shell(serial, "settings put secure mock_location 1")
            if exit_code != 0:
                logger.warning(f"Failed to enable mock_location on {device_id}")

            exit_code, output = await adb_client.shell(
                serial, f"emu geo fix {longitude} {latitude}"
            )
            if exit_code == 0:
                logger.info(f"Mock location set for {device_id}: {latitude},{longitude}")
                return True

            exit_code, _ = await adb_client.shell(
                serial,
                f"am broadcast -a com.android.intent.action.SET_LOCATION "
                f"--es latitude '{latitude}' --es longitude '{longitude}'",
            )

            exit_code, _ = await adb_client.shell(
                serial, f"settings put global location_previous_latitude {latitude}"
            )
            await adb_client.shell(
                serial, f"settings put global location_previous_longitude {longitude}"
            )

            logger.info(f"Mock location applied for {device_id}: {latitude},{longitude}")
            return True
        except Exception as e:
            logger.error(f"mock_location error: {e}")
            return False
