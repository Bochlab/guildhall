# The ADL LRS conformance suite at the pinned commit, the build context. It has no lock file: --before takes every
# dependency as it was on the day of that commit.
FROM node:18@sha256:c6ae79e38498325db67193d391e6ec1d224d96c693a8a4d943498556716d3783
RUN mkdir /lrs && chown node:node /lrs
WORKDIR /lrs
COPY --chown=node:node . /lrs
USER node
RUN npm install --no-audit --no-fund --before=2025-09-05
