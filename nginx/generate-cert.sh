#!/bin/sh
set -eu

cert_dir=/etc/nginx/certs
if [ -s "$cert_dir/aquagraph.crt" ] && [ -s "$cert_dir/aquagraph.key" ]; then
  exit 0
fi

umask 077
openssl req -x509 -newkey rsa:2048 -sha256 -noenc -days 365 \
  -subj /CN=aquagraph.jp \
  -addext subjectAltName=DNS:aquagraph.jp \
  -keyout "$cert_dir/aquagraph.key" \
  -out "$cert_dir/aquagraph.crt"
