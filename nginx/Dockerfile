FROM nginx:1.28-alpine
RUN apk add --no-cache openssl
COPY default.conf /etc/nginx/conf.d/default.conf
COPY --chmod=0755 generate-cert.sh /docker-entrypoint.d/40-generate-cert.sh
