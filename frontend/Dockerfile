FROM node:24-alpine AS runtime
WORKDIR /app
COPY --chmod=0444 server.ts register.html login.html profile.html tank-new.html tank-list.html tank-detail.html component-new.html component-history.html growth-new.html ./
COPY --chmod=0444 brand.css aquagraph.svg favicon.svg favicon.ico ./
USER node
CMD ["node", "server.ts"]

FROM runtime AS test
COPY --chmod=0444 server.test.ts ./
CMD ["node", "--test", "server.test.ts"]
