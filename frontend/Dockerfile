FROM node:24-alpine AS runtime
WORKDIR /app
COPY server.ts ./
USER node
CMD ["node", "server.ts"]

FROM runtime AS test
COPY server.test.ts ./
CMD ["node", "--test", "server.test.ts"]
