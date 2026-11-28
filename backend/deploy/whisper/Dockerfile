# syntax=docker/dockerfile:1.7
# whisper.cpp HTTP server built from a pinned upstream release.
FROM debian:bookworm-slim AS build
ARG WHISPER_VERSION=v1.9.6
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates git cmake g++ make \
 && rm -rf /var/lib/apt/lists/*
RUN git clone --depth 1 --branch "${WHISPER_VERSION}" https://github.com/ggml-org/whisper.cpp /src
WORKDIR /src
RUN cmake -B build -DBUILD_SHARED_LIBS=OFF -DWHISPER_BUILD_TESTS=OFF -DCMAKE_BUILD_TYPE=Release \
 && cmake --build build --config Release -j"$(nproc)" --target whisper-server

FROM debian:bookworm-slim
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates curl ffmpeg libgomp1 \
 && rm -rf /var/lib/apt/lists/* \
 && useradd --system --uid 10001 whisper
COPY --from=build /src/build/bin/whisper-server /usr/local/bin/whisper-server
USER whisper
EXPOSE 8178
HEALTHCHECK --interval=15s --timeout=5s --start-period=60s --retries=5 CMD curl -fsS http://127.0.0.1:8178/ >/dev/null || exit 1
# --convert uses ffmpeg so any sample rate the API forwards is accepted.
ENTRYPOINT ["whisper-server", "--host", "0.0.0.0", "--port", "8178", "--convert"]
CMD ["-m", "/models/ggml-large-v3-turbo-q5_0.bin", "-l", "hi"]
