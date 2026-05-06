#!/usr/bin/env python3
"""
E2E WebSocket Test - Verify video stream reaches the client
Tests the complete flow: Agent -> Stream Server -> User WebSocket
"""
import asyncio
import json
import sys
import websockets
from datetime import datetime

# Configuration
STREAM_SERVER_URL = "ws://111.231.192.204:8081"
DEVICE_ID = "D69B6668A"
MONGO_DEVICE_ID = "69b6668a37858eeee8585b83"

# JWT token from stream session API (fresh token)
USER_TOKEN = "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJkZXZpY2VfaWQiOiJENjlCNjY2OEEiLCJhZ2VudF9pZCI6IiIsInVzZXJfaWQiOiI2OWFlNjU4NTI3Mjc5NzYwZGM3MTM5MTIiLCJwZXJtaXNzaW9ucyI6WyJ2aWV3IiwiY29udHJvbCJdLCJzZXNzaW9uX2lkIjoic2Vzc19YZTAxTWJDWkZaOVlYOFJzNFhMTHNEUHNWTk5yMWxueSIsImlzcyI6ImNsb3VkcGhvbmUtc3RyZWFtIiwiZXhwIjoxNzczNTc0ODU5LCJuYmYiOjE3NzM1NzQ1NTksImlhdCI6MTc3MzU3NDU1OSwianRpIjoic2Vzc19YZTAxTWJDWkZaOVlYOFJzNFhMTHNEUHNWTk5yMWxueSJ9.hXlKseaKeUSIwQF6-_wiB72HNBj9vzdHwl-f8Jop52s"


async def test_user_websocket():
    """Test user WebSocket connection and video frame reception"""
    ws_url = f"{STREAM_SERVER_URL}/ws/user"

    print(f"\n{'='*60}")
    print(f"E2E WebSocket Test - {datetime.now().isoformat()}")
    print(f"{'='*60}")
    print(f"[WS] Connecting to: {ws_url}")
    print(f"[WS] Device ID: {DEVICE_ID}")
    print(f"[WS] Token (first 50 chars): {USER_TOKEN[:50]}...")

    frame_count = 0
    total_bytes = 0
    frame_types = {}

    try:
        async with websockets.connect(
            ws_url,
            ping_interval=20,
            ping_timeout=10,
        ) as ws:
            print(f"[WS] ✓ Connected to Stream Server")

            # Send authentication message
            auth_msg = {
                "type": "auth",
                "token": USER_TOKEN,
                "device_id": DEVICE_ID,
            }
            await ws.send(json.dumps(auth_msg))
            print(f"[WS] → Sent auth message")

            # Receive messages
            timeout_count = 0
            max_timeouts = 3

            while timeout_count < max_timeouts:
                try:
                    message = await asyncio.wait_for(ws.recv(), timeout=5.0)

                    # Try to parse as JSON first (control messages)
                    try:
                        data = json.loads(message)
                        msg_type = data.get("type", "unknown")
                        print(f"[WS] ← Received JSON message: type={msg_type}")

                        if msg_type == "auth_success":
                            print(f"[WS] ✓ Authentication successful!")
                            print(f"[WS]   Session: {data.get('session_id', 'N/A')}")
                        elif msg_type == "error":
                            print(f"[WS] ✗ Error: {data.get('message', 'Unknown error')}")
                        elif msg_type == "device_status":
                            print(f"[WS]   Status: {data.get('status', 'Unknown')}")

                    except json.JSONDecodeError:
                        # Binary data - video frame
                        frame_count += 1
                        frame_size = len(message)
                        total_bytes += frame_size

                        # Determine frame type from H.264 NAL unit
                        if frame_size > 0:
                            nal_type = message[0] & 0x1F if message[0] & 0x80 else message[0]
                            if nal_type == 5:
                                frame_type_str = "I帧(IDR)"
                            elif nal_type == 1:
                                frame_type_str = "P帧"
                            elif nal_type == 7:
                                frame_type_str = "SPS"
                            elif nal_type == 8:
                                frame_type_str = "PPS"
                            else:
                                frame_type_str = f"NAL({nal_type})"

                            frame_types[frame_type_str] = frame_types.get(frame_type_str, 0) + 1

                            if frame_count <= 10 or frame_count % 50 == 0:
                                print(f"[WS] ← Frame #{frame_count}: {frame_size} bytes, {frame_type_str}")

                    timeout_count = 0  # Reset timeout counter on successful receive

                except asyncio.TimeoutError:
                    timeout_count += 1
                    print(f"[WS] ⏱ Timeout waiting for message ({timeout_count}/{max_timeouts})")

                # Exit after receiving some frames
                if frame_count >= 100:
                    print(f"[WS] Received 100 frames, stopping test")
                    break

    except websockets.exceptions.ConnectionClosed as e:
        print(f"[WS] ✗ Connection closed: {e}")
    except Exception as e:
        print(f"[WS] ✗ Error: {e}")
        import traceback
        traceback.print_exc()

    # Summary
    print(f"\n{'='*60}")
    print(f"Test Summary")
    print(f"{'='*60}")
    print(f"Total frames received: {frame_count}")
    print(f"Total bytes received: {total_bytes:,}")
    if frame_count > 0:
        print(f"Average frame size: {total_bytes // frame_count:,} bytes")
    print(f"Frame types: {frame_types}")

    if frame_count > 0:
        print(f"\n✅ E2E TEST PASSED - Video stream is reaching the client!")
        return True
    else:
        print(f"\n❌ E2E TEST FAILED - No video frames received")
        return False


async def test_agent_websocket():
    """Test Agent WebSocket connection to Stream Server"""
    # First we need to get the agent token from the API
    # For now, this is informational
    print(f"\n[INFO] Agent WebSocket flow:")
    print(f"  1. Agent connects to: ws://111.231.192.204:8081/ws/agent")
    print(f"  2. Agent sends auth with JWT from session creation")
    print(f"  3. Agent forwards video frames from scrcpy to Stream Server")
    print(f"  4. Stream Server forwards frames to connected users")
    print(f"\n[INFO] To test agent connection, check agent logs for:")
    print(f"  - [WS_AGENT] Connected to Stream Server")
    print(f"  - [WS_AGENT] Frame forwarded: N bytes")


async def main():
    """Run E2E tests"""
    print("\n" + "="*60)
    print("Cloud Phone E2E WebSocket Test")
    print("="*60)

    # Test user WebSocket
    success = await test_user_websocket()

    # Info about agent WebSocket
    await test_agent_websocket()

    return 0 if success else 1


if __name__ == "__main__":
    exit_code = asyncio.run(main())
    sys.exit(exit_code)
