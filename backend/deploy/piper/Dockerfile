# syntax=docker/dockerfile:1.7
# Piper text-to-speech HTTP server.
FROM python:3.12-slim
ARG PIPER_VERSION=1.8.0
RUN pip install --no-cache-dir "piper-tts[http]==${PIPER_VERSION}" \
 && useradd --system --uid 10002 piper
USER piper
EXPOSE 5055
HEALTHCHECK --interval=15s --timeout=5s --start-period=20s --retries=5 \
  CMD python -c "import urllib.request; urllib.request.urlopen('http://127.0.0.1:5055/voices', timeout=3)"
ENTRYPOINT ["python", "-m", "piper.http_server", "--host", "0.0.0.0", "--port", "5055", "--data-dir", "/models/piper"]
CMD ["-m", "hi_IN-pratham-medium"]
