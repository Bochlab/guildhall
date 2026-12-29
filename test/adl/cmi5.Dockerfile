# The ADL LMS test suite (lts/ at the pinned commit, the build context) with the Chromium its Puppeteer pins.
FROM node:18@sha256:c6ae79e38498325db67193d391e6ec1d224d96c693a8a4d943498556716d3783
RUN apt-get update && apt-get install -y --no-install-recommends libnss3 libatk1.0-0 libatk-bridge2.0-0 libcups2 libdrm2 \
    libxkbcommon0 libxcomposite1 libxdamage1 libxrandr2 libgbm1 libpango-1.0-0 libcairo2 libasound2 libxshmfence1 \
    libx11-xcb1 libxss1 libgtk-3-0 && rm -rf /var/lib/apt/lists/*
# Puppeteer pins no Chromium for arm64, and takes the system's from this path.
RUN [ "$(dpkg --print-architecture)" != arm64 ] || { apt-get update && apt-get install -y --no-install-recommends chromium && \
    rm -rf /var/lib/apt/lists/* && ln -s chromium /usr/bin/chromium-browser; }
RUN mkdir /lts && chown node:node /lts
WORKDIR /lts
COPY --chown=node:node . /lts
USER node
# The pinned webpack hashes with MD4, which Node 18 only offers through the legacy OpenSSL provider.
RUN npm ci --no-audit --no-fund && cd pkg && NODE_OPTIONS=--openssl-legacy-provider npx webpack
