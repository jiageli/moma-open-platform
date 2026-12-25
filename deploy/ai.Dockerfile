FROM python:3.11-slim
WORKDIR /app
ENV PYTHONDONTWRITEBYTECODE=1 PYTHONUNBUFFERED=1 MOMA_AI_ADDR=:18151 MOMA_LLM_MODEL=DeepSeek-V4.1-Flash
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates && rm -rf /var/lib/apt/lists/*
COPY ai/requirements.txt ./requirements.txt
RUN pip install --no-cache-dir -r requirements.txt
COPY ai/app ./app
EXPOSE 18151
CMD ["uvicorn", "app.main:app", "--host", "0.0.0.0", "--port", "18151"]
