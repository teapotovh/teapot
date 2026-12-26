#!/usr/bin/env bash
set -euo pipefail

usage() {
  echo "usage: $0 <username>" >&2
  echo "run this script with an admin kubeconfig in KUBECONFIG" >&2
}

if [[ $# -ne 1 ]]; then
  usage
  exit 1
fi

user=$1

umask 077

tmpdir=$(mktemp -d)
trap 'rm -rf "${tmpdir}"' EXIT
output=$(mktemp "/tmp/${user}.kubeconfig.XXXXXX")

token_data=$(kubectl --namespace "${user}" get secret "${user}-serviceaccount-token" -o jsonpath='{.data.token}')
if [[ -z "${token_data}" ]]; then
  echo "the token secret is not ready" >&2
  exit 1
fi
token=$(printf '%s' "${token_data}" | base64 --decode)
server=$(kubectl config view --raw --minify --flatten -o jsonpath='{.clusters[0].cluster.server}')
ca_data=$(kubectl config view --raw --minify --flatten -o jsonpath='{.clusters[0].cluster.certificate-authority-data}')
insecure=$(kubectl config view --raw --minify --flatten -o jsonpath='{.clusters[0].cluster.insecure-skip-tls-verify}')

if [[ -n "${ca_data}" ]]; then
  printf '%s' "${ca_data}" | base64 --decode > "${tmpdir}/ca.crt"
  kubectl config --kubeconfig "${tmpdir}/config" set-cluster "${user}" \
    --server "${server}" \
    --certificate-authority "${tmpdir}/ca.crt" \
    --embed-certs=true
elif [[ "${insecure}" == "true" ]]; then
  kubectl config --kubeconfig "${tmpdir}/config" set-cluster "${user}" \
    --server "${server}" \
    --insecure-skip-tls-verify=true
else
  echo "could not read the cluster CA from the current kubeconfig" >&2
  exit 1
fi

kubectl config --kubeconfig "${tmpdir}/config" set-credentials "${user}" --token "${token}"
kubectl config --kubeconfig "${tmpdir}/config" set-context "${user}" \
  --cluster "${user}" \
  --namespace "${user}" \
  --user "${user}"
kubectl config --kubeconfig "${tmpdir}/config" use-context "${user}"

cp "${tmpdir}/config" "${output}"
chmod 600 "${output}"
echo "wrote ${output}"
