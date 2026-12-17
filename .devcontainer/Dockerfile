# SPDX-License-Identifier: Apache-2.0
# SPDX-FileCopyrightText: The Pumi Authors

# The one image for development and CI, as in the core repository (decisions
# 0089 and 0113). CI tags it with the git tree hash of this directory, so any
# change here builds a new image. The image that runs the adapter has Python
# and the pinned lizard (decision 0395).

# The official golang image for the newest Go release, pinned by the digest of
# its multi-platform index. It includes gcc, which -race needs.
FROM golang:1.27.5-trixie@sha256:0927a69e8e51ee2a7c8a9eebd81faf0dc9b363f3192a7e84f8c9b41635565f3c

LABEL org.opencontainers.image.source=https://github.com/getpumi/adapter-lizard

COPY install-tools.sh /tmp/install-tools.sh
COPY lizard/requirements.txt /usr/local/lib/lizard/requirements.txt
RUN /tmp/install-tools.sh && rm /tmp/install-tools.sh

# The python3 of lizard's virtual environment comes first, so the adapter's
# python3 imports the pinned lizard.
ENV PATH=/usr/local/lib/lizard/bin:$PATH
