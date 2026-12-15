#!/usr/bin/env bash
# Isolated two-device lab only. Use a managed CA for longer-lived installations.
set -euo pipefail
umask 077
if [[ $# -ne 2 || ! $1 =~ ^(10\.|172\.(1[6-9]|2[0-9]|3[01])\.|192\.168\.)[0-9.]+$ ]]; then
  echo "Usage: bash deploy/issue-demo-certs.sh PRIVATE_IPV4 NEW_DIRECTORY" >&2
  exit 2
fi
ip=$1
mkdir -- "$2"
cd -- "$2"
mkdir server lead member
trap 'rm -f -- issuer.key issuer.pem request.csr extensions.cnf' EXIT
openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -days 90 \
  -subj '/CN=Handoff Lab CA' -addext 'basicConstraints=critical,CA:TRUE,pathlen:0' \
  -addext 'keyUsage=critical,keyCertSign,cRLSign' -keyout issuer.key -out issuer.pem
for device in server lead member; do
  name=client
  purpose=sslclient
  echo 'extendedKeyUsage=clientAuth' >extensions.cnf
  if [[ $device == server ]]; then
    name=server
    purpose=sslserver
    printf 'extendedKeyUsage=serverAuth\nsubjectAltName=IP:%s\n' "$ip" >extensions.cnf
  fi
  echo 'basicConstraints=critical,CA:FALSE' >>extensions.cnf
  echo 'keyUsage=critical,digitalSignature' >>extensions.cnf
  cp issuer.pem "$device/ca.pem"
  openssl req -new -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes \
    -subj "/CN=handoff-$device" -keyout "$device/$name.key" -out request.csr
  openssl x509 -req -days 89 -in request.csr -CA issuer.pem -CAkey issuer.key \
    -set_serial "0x$(openssl rand -hex 16)" -extfile extensions.cnf -out "$device/$name.pem"
  openssl verify -CAfile issuer.pem -purpose "$purpose" "$device/$name.pem"
done
openssl x509 -in server/server.pem -noout -checkip "$ip" -enddate
