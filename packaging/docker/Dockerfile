# Gapura in a container, for a NAS or a machine that already runs everything in
# Docker. What that costs in isolation: docs/install.md, "Docker".
#
# It packs the very program of a release instead of building another one:
#
#   make release-local
#   docker build -t gapura -f packaging/docker/Dockerfile .
FROM debian:13-slim

ARG TARGETARCH
# What games and their install scripts expect of a machine. SteamCMD is a 32-bit
# program and exists for x86-64 only.
RUN set -eu; \
	apt-get update; \
	apt-get install -y --no-install-recommends \
		bzip2 ca-certificates curl file libatomic1 libicu76 procps tini unzip xz-utils \
		$([ "$TARGETARCH" != amd64 ] || echo lib32gcc-s1 lib32stdc++6); \
	rm -rf /var/lib/apt/lists/*; \
	useradd --uid 1000 --home-dir /data --no-create-home --shell /bin/bash gapura; \
	install -d -o gapura -g gapura -m 700 /data

# The program with its licence and those of the work inside it.
ADD dist/gapura_linux_${TARGETARCH}.tar.gz /opt/gapura/
COPY packaging/docker/entrypoint.sh /usr/local/bin/entrypoint
RUN ln -s /opt/gapura/gapura /usr/local/bin/gapura

# HOME too, for programs that ask for it and for a uid without a name.
ENV GAPURA_DATA=/data GAPURA_DRIVER=process HOME=/data
USER gapura
VOLUME /data
WORKDIR /data
EXPOSE 8420 2022
# A node has no page to ask, so there it only has to be running.
HEALTHCHECK --interval=30s --timeout=5s --start-period=20s \
	CMD pgrep -f '^gapura node( |$)' >/dev/null || curl -fsS -o /dev/null http://127.0.0.1:8420/healthz
ENTRYPOINT ["tini", "--", "entrypoint"]
CMD ["serve"]
