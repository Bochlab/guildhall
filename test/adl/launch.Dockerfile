# ADL's CATAPULT player (player/ at the pinned commit, the build context). Its own Dockerfile no longer builds, as its lock
# file lacks some of its package.json: npm install keeps what the lock names, and --before takes the rest as it was on the
# day after that commit.
FROM node:18@sha256:c6ae79e38498325db67193d391e6ec1d224d96c693a8a4d943498556716d3783
RUN mkdir /player && chown node:node /player
WORKDIR /player
COPY --chown=node:node service /player
COPY --chown=node:node migrations /player/migrations
USER node
RUN rm -f yarn.lock node_modules.tar.gz && npm install --omit=dev --no-audit --no-fund --before=2026-01-21
CMD ["sh", "-c", "npx knex migrate:latest && exec node index.js"]
