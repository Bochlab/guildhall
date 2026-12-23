# The ADL LRS conformance suite at the pinned commit, the build context. It has no lock file: --before takes every
# dependency as it was on the day of that commit.
FROM node:18
RUN mkdir /lrs && chown node:node /lrs
WORKDIR /lrs
COPY --chown=node:node . /lrs
USER node
RUN npm install --no-audit --no-fund --before=2025-09-05
