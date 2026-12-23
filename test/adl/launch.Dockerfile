# ADL's CATAPULT player (player/ at the pinned commit, the build context). Its own Dockerfile no longer builds, as its lock
# file lacks some of its package.json: npm install keeps what the lock names, and --before takes the rest as it was on the
# day after that commit.
FROM node:18
RUN mkdir /player && chown node:node /player
WORKDIR /player
COPY --chown=node:node service /player
COPY --chown=node:node migrations /player/migrations
USER node
RUN rm -f yarn.lock node_modules.tar.gz && npm install --omit=dev --no-audit --no-fund --before=2026-01-21
CMD ["sh", "-c", "npx knex migrate:latest && exec node index.js"]
