"""Runtime configuration for the MoMA AI service.

Secrets are read from environment variables only. They are never written to
logs, responses, files or errors.
"""
from __future__ import annotations

import os
from dataclasses import dataclass, field

DEFAULT_BASE_URL = "http://36.137.99.178:30005/v1"
DEFAULT_MODEL = "DeepSeek-V4.1-Flash"
DEFAULT_TIMEOUT_SECONDS = 60.0
DEFAULT_MAX_TOKENS = 2048
DEFAULT_MAX_RETRIES = 1
DEFAULT_CONNECT_TIMEOUT_SECONDS = 10.0
SERVICE_NAME = "moma-ai"
SERVICE_VERSION = "1.0.0"
PROVIDER = "openai-compatible"


def _env_text(name: str, default: str = "") -> str:
    value = os.getenv(name)
    if value is None:
        return default
    return value.strip()


def _env_float(name: str, default: float) -> float:
    raw = os.getenv(name)
    if raw is None or not raw.strip():
        return default
    try:
        value = float(raw.strip())
    except ValueError:
        return default
    if value <= 0:
        return default
    return min(value, 300.0)


def _env_int(name: str, default: int, low: int, high: int) -> int:
    raw = os.getenv(name)
    if raw is None or not raw.strip():
        return default
    try:
        value = int(float(raw.strip()))
    except ValueError:
        return default
    return max(low, min(high, value))


@dataclass(frozen=True)
class Settings:
    api_key: str = field(default="", repr=False)
    base_url: str = DEFAULT_BASE_URL
    model: str = DEFAULT_MODEL
    timeout_seconds: float = DEFAULT_TIMEOUT_SECONDS
    max_tokens: int = DEFAULT_MAX_TOKENS
    max_retries: int = DEFAULT_MAX_RETRIES
    connect_timeout_seconds: float = DEFAULT_CONNECT_TIMEOUT_SECONDS
    provider: str = PROVIDER
    service_name: str = SERVICE_NAME
    service_version: str = SERVICE_VERSION

    @classmethod
    def from_env(cls) -> "Settings":
        model = _env_text("MOMA_LLM_MODEL", DEFAULT_MODEL) or DEFAULT_MODEL
        base_url = _env_text("MOMA_LLM_BASE_URL", DEFAULT_BASE_URL) or DEFAULT_BASE_URL
        timeout = _env_float("MOMA_LLM_TIMEOUT_SECONDS", DEFAULT_TIMEOUT_SECONDS)
        max_tokens = _env_int("MOMA_LLM_MAX_TOKENS", DEFAULT_MAX_TOKENS, 1, 8192)
        max_retries = _env_int("MOMA_LLM_MAX_RETRIES", DEFAULT_MAX_RETRIES, 0, 2)
        connect_timeout = min(DEFAULT_CONNECT_TIMEOUT_SECONDS, timeout)
        return cls(
            api_key=_env_text("MOMA_LLM_API_KEY"),
            base_url=base_url,
            model=model,
            timeout_seconds=timeout,
            max_tokens=max_tokens,
            max_retries=max_retries,
            connect_timeout_seconds=connect_timeout,
        )

    @property
    def model_configured(self) -> bool:
        return bool(self.api_key)

    @property
    def chat_completions_url(self) -> str:
        base = (self.base_url or DEFAULT_BASE_URL).strip()
        if base.endswith("/chat/completions"):
            return base
        return base.rstrip("/") + "/chat/completions"

    def public_summary(self) -> dict:
        return {
            "model_configured": self.model_configured,
            "model": self.model,
            "provider": self.provider,
            "service": self.service_name,
            "version": self.service_version,
        }
