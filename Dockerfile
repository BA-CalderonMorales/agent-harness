# syntax=docker/dockerfile:1

# Multi-stage build for the std-only Blood agent-harness image.
#
# The image is also the runtime OpenShell expects: an unprivileged
# "sandbox" user, a writable /workspace, and the tools the agent's shell
# needs (bash, curl, git, CA certificates).

FROM ubuntu:24.04 AS build

ENV DEBIAN_FRONTEND=noninteractive

RUN apt-get update \
    && apt-get install -y --no-install-recommends \
        ca-certificates \
        clang \
        curl \
        xz-utils \
    && rm -rf /var/lib/apt/lists/*

RUN curl -fsSL https://blood-lang.org/install.sh | sh
ENV PATH="/root/.blood/bin:${PATH}"

WORKDIR /src
COPY package.blood ./
COPY src/ ./src/

RUN blood build --release -o /out/agent-harness

FROM ubuntu:24.04

ENV DEBIAN_FRONTEND=noninteractive \
    HOME=/home/sandbox \
    XDG_CONFIG_HOME=/home/sandbox/.config \
    XDG_DATA_HOME=/home/sandbox/.local/share

RUN apt-get update \
    && apt-get install -y --no-install-recommends \
        bash \
        ca-certificates \
        curl \
        git \
        openssh-client \
    && rm -rf /var/lib/apt/lists/*

# OpenShell's policy defaults expect an unprivileged "sandbox" user.
# The base image already owns uid 1000 with the "ubuntu" account, so
# that account goes first: the harness user keeps a predictable uid,
# which is what makes a bind-mounted workspace usable.
RUN (id ubuntu >/dev/null 2>&1 && userdel -r ubuntu || true) \
    && useradd --create-home --uid 1000 --shell /bin/bash sandbox \
    && mkdir -p /workspace \
    && chown sandbox:sandbox /workspace

COPY --from=build /out/agent-harness /usr/local/bin/agent-harness

USER sandbox
WORKDIR /workspace

ENTRYPOINT ["/usr/local/bin/agent-harness"]
