# SPDX-License-Identifier: Apache-2.0
# SPDX-FileCopyrightText: The Pumi Authors

# The one image for development and CI, as in the core repository (decisions
# 0089 and 0113). CI tags it with the git tree hash of this directory, so any
# change here builds a new image. The image that runs the adapter has Python
# and the pinned lizard (decision 0395).

# The official golang image for the newest Go release, pinned by the digest of
# its multi-platform index. It includes gcc, which -race needs.
FROM golang:1.27.4-trixie@sha256:0265811751813d84b20ece57dc7af6c2f9832595c5e8dc3d138f05aca9f9bf28

LABEL org.opencontainers.image.source=https://github.com/getpumi/adapter-lizard

COPY install-tools.sh /tmp/install-tools.sh
COPY lizard/requirements.txt /usr/local/lib/lizard/requirements.txt
RUN /tmp/install-tools.sh && rm /tmp/install-tools.sh

# The python3 of lizard's virtual environment comes first, so the adapter's
# python3 imports the pinned lizard.
ENV PATH=/usr/local/lib/lizard/bin:$PATH
