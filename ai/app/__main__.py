"""Direct entrypoint honoring MOMA_AI_ADDR (default :18151)."""
from __future__ import annotations

import os

import uvicorn


def _address(value: str) -> tuple[str, int]:
    text = (value or ":18151").strip()
    if text.startswith(":"):
        host = "0.0.0.0"
        port_text = text[1:]
    elif ":" in text:
        host, port_text = text.rsplit(":", 1)
        host = host or "0.0.0.0"
    else:
        host = "0.0.0.0"
        port_text = text
    try:
        port = int(port_text)
    except ValueError:
        port = 18151
    return host, port


if __name__ == "__main__":
    host, port = _address(os.getenv("MOMA_AI_ADDR", ":18151"))
    uvicorn.run("app.main:app", host=host, port=port)
