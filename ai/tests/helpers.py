"""Shared unit-test helpers. Upstream responses are injected via httpx transport."""
from __future__ import annotations

import json
import sys
from contextlib import contextmanager
from pathlib import Path
from typing import Any, Callable

import httpx
from fastapi.testclient import TestClient

ROOT = Path(__file__).resolve().parents[1]
if str(ROOT) not in sys.path:
    sys.path.insert(0, str(ROOT))

from app.config import Settings  # noqa: E402
from app.main import create_app  # noqa: E402

SECRET = "unit-test-secret-key-XYZ"
MODEL = "DeepSeek-V4.1-Flash"


def make_settings(**overrides: Any) -> Settings:
    values: dict[str, Any] = {
        "api_key": SECRET,
        "base_url": "http://unit.test/v1",
        "model": MODEL,
        "timeout_seconds": 2.0,
        "max_tokens": 256,
        "max_retries": 1,
        "connect_timeout_seconds": 1.0,
    }
    values.update(overrides)
    return Settings(**values)


def completion_payload(
    content: str = "水稻叶片发黄时建议先观察叶尖与新叶，结合田间墒情与植保指导判断追肥时机。",
    *,
    model: str = "DeepSeek-V4.1-Flash-1017",
    prompt_tokens: int = 12,
    completion_tokens: int = 20,
    total_tokens: int = 32,
) -> dict:
    return {
        "id": "chatcmpl-unit",
        "object": "chat.completion",
        "created": 1766000000,
        "model": model,
        "choices": [
            {
                "index": 0,
                "message": {"role": "assistant", "content": content},
                "finish_reason": "stop",
            }
        ],
        "usage": {
            "prompt_tokens": prompt_tokens,
            "completion_tokens": completion_tokens,
            "total_tokens": total_tokens,
        },
    }


def json_transport(payload: dict, *, status: int = 200, records: list | None = None):
    def handler(request: httpx.Request) -> httpx.Response:
        if records is not None:
            records.append(request)
        return httpx.Response(status, json=payload, request=request)

    return httpx.MockTransport(handler)


def handler_transport(
    handler: Callable[[httpx.Request], httpx.Response],
    records: list | None = None,
):
    def wrapped(request: httpx.Request) -> httpx.Response:
        if records is not None:
            records.append(request)
        return handler(request)

    return httpx.MockTransport(wrapped)


class _RecordingTransport(httpx.AsyncBaseTransport):
    def __init__(self, inner: httpx.AsyncBaseTransport, records: list):
        self.inner = inner
        self.records = records

    async def handle_async_request(self, request: httpx.Request) -> httpx.Response:
        self.records.append(request)
        return await self.inner.handle_async_request(request)

    async def aclose(self) -> None:
        await self.inner.aclose()


@contextmanager
def upstream_client(
    handler: Callable[[httpx.Request], httpx.Response] | httpx.MockTransport,
    settings: Settings | None = None,
    records: list | None = None,
):
    settings = settings or make_settings()
    captured = records if records is not None else []
    if isinstance(handler, httpx.MockTransport):
        inner: httpx.AsyncBaseTransport = handler
    else:
        inner = httpx.MockTransport(handler)
    transport = _RecordingTransport(inner, captured)
    app = create_app(settings=settings, transport=transport)
    with TestClient(app) as client:
        yield client, captured


def request_json(request: httpx.Request) -> dict:
    return json.loads(request.content.decode("utf-8"))
