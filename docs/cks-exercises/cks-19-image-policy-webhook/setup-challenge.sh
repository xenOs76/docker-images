#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
KUBECTL="${KUBECTL:-kubectl}"
WEBHOOK_IMAGE="${WEBHOOK_IMAGE:-ghcr.io/xenos76/docker-images/image-policy-webhook:latest}"
ADMISSION_DIR="${ADMISSION_DIR:-/etc/kubernetes/admission}"
CERTS_DIR="${CERTS_DIR:-${ADMISSION_DIR}/certs}"
MANIFESTS_DIR="${MANIFESTS_DIR:-/etc/kubernetes/manifests}"
STATIC_POD_MANIFEST="${MANIFESTS_DIR}/image-policy-webhook.yaml"
WEBHOOK_KUBECONFIG="${ADMISSION_DIR}/webhook-kubeconfig.yaml"
ADM="${SCRIPT_DIR}/output/admission"

SUDO=""
if [[ "${EUID}" -ne 0 ]]; then
  SUDO="sudo"
fi

rm -rf "${SCRIPT_DIR}/output"
mkdir -p "${ADM}"

TMP_DIR="$(mktemp -d)"
trap 'rm -rf "${TMP_DIR}"' EXIT

cat <<EOF > "${ADM}/image-policy-webhook.yaml"
apiVersion: v1
kind: Pod
metadata:
  name: image-policy-webhook
  namespace: kube-system
  labels:
    component: image-policy-webhook
    tier: control-plane
spec:
  hostNetwork: true
  priorityClassName: system-node-critical
  securityContext:
    seccompProfile:
      type: RuntimeDefault
  containers:
    - name: image-policy-webhook
      image: ${WEBHOOK_IMAGE}
      imagePullPolicy: IfNotPresent
      args:
        - -addr=127.0.0.1:8444
        - -health-addr=127.0.0.1:8081
        - -tls-cert-file=/etc/kubernetes/admission/certs/server.crt
        - -tls-key-file=/etc/kubernetes/admission/certs/server.key
        - -tls-client-ca-file=/etc/kubernetes/admission/certs/ca.crt
        - -require-digest=true
        - -disallow-latest-tag=true
        - -exempt-namespaces=kube-system
        - -audit-only=false
      livenessProbe:
        httpGet:
          host: 127.0.0.1
          path: /healthz
          port: 8081
          scheme: HTTP
        initialDelaySeconds: 5
        periodSeconds: 10
      readinessProbe:
        httpGet:
          host: 127.0.0.1
          path: /readyz
          port: 8081
          scheme: HTTP
        initialDelaySeconds: 3
        periodSeconds: 5
      resources:
        requests:
          cpu: 25m
          memory: 32Mi
        limits:
          memory: 128Mi
      securityContext:
        allowPrivilegeEscalation: false
        readOnlyRootFilesystem: true
        runAsNonRoot: true
        runAsUser: 65532
        runAsGroup: 65532
        capabilities:
          drop:
            - ALL
      volumeMounts:
        - name: certs
          mountPath: /etc/kubernetes/admission/certs
          readOnly: true
  volumes:
    - name: certs
      hostPath:
        path: ${CERTS_DIR}
        type: Directory
EOF

if ${SUDO} test -d "${MANIFESTS_DIR}"; then
  ${SUDO} mkdir -p "${CERTS_DIR}"

  if ! ( ${SUDO} test -f "${CERTS_DIR}/ca.crt" \
    && ${SUDO} test -f "${CERTS_DIR}/server.crt" \
    && ${SUDO} test -f "${CERTS_DIR}/server.key" \
    && ${SUDO} test -f "${CERTS_DIR}/client.crt" \
    && ${SUDO} test -f "${CERTS_DIR}/client.key" ); then
    cat > "${TMP_DIR}/server.cnf" <<'EOF'
[req]
distinguished_name = req_distinguished_name
prompt = no

[req_distinguished_name]
CN = image-policy-webhook

[v3_ext]
basicConstraints = CA:FALSE
keyUsage = critical, digitalSignature, keyEncipherment
extendedKeyUsage = serverAuth
subjectAltName = @alt_names

[alt_names]
IP.1 = 127.0.0.1
DNS.1 = localhost
EOF

    cat > "${TMP_DIR}/client.cnf" <<'EOF'
[req]
distinguished_name = req_distinguished_name
prompt = no

[req_distinguished_name]
CN = kube-apiserver

[v3_ext]
basicConstraints = CA:FALSE
keyUsage = critical, digitalSignature, keyEncipherment
extendedKeyUsage = clientAuth
EOF

    openssl genrsa -out "${TMP_DIR}/ca.key" 2048 2>/dev/null
    openssl req -x509 -new -nodes -key "${TMP_DIR}/ca.key" -sha256 -days 365 \
      -subj "/CN=image-policy-webhook-ca" \
      -out "${TMP_DIR}/ca.crt" 2>/dev/null

    openssl genrsa -out "${TMP_DIR}/server.key" 2048 2>/dev/null
    openssl req -new -key "${TMP_DIR}/server.key" -config "${TMP_DIR}/server.cnf" \
      -out "${TMP_DIR}/server.csr" 2>/dev/null
    openssl x509 -req -in "${TMP_DIR}/server.csr" \
      -CA "${TMP_DIR}/ca.crt" -CAkey "${TMP_DIR}/ca.key" -CAcreateserial \
      -out "${TMP_DIR}/server.crt" -days 365 -sha256 \
      -extfile "${TMP_DIR}/server.cnf" -extensions v3_ext 2>/dev/null

    openssl genrsa -out "${TMP_DIR}/client.key" 2048 2>/dev/null
    openssl req -new -key "${TMP_DIR}/client.key" -config "${TMP_DIR}/client.cnf" \
      -out "${TMP_DIR}/client.csr" 2>/dev/null
    openssl x509 -req -in "${TMP_DIR}/client.csr" \
      -CA "${TMP_DIR}/ca.crt" -CAkey "${TMP_DIR}/ca.key" -CAcreateserial \
      -out "${TMP_DIR}/client.crt" -days 365 -sha256 \
      -extfile "${TMP_DIR}/client.cnf" -extensions v3_ext 2>/dev/null

    ${SUDO} install -m 0644 "${TMP_DIR}/ca.crt" "${CERTS_DIR}/ca.crt"
    ${SUDO} install -m 0644 "${TMP_DIR}/server.crt" "${CERTS_DIR}/server.crt"
    ${SUDO} install -o 65532 -g 65532 -m 0600 "${TMP_DIR}/server.key" "${CERTS_DIR}/server.key"
    ${SUDO} install -m 0644 "${TMP_DIR}/client.crt" "${CERTS_DIR}/client.crt"
    ${SUDO} install -m 0600 "${TMP_DIR}/client.key" "${CERTS_DIR}/client.key"
    ${SUDO} touch "${ADMISSION_DIR}/.cks-19-managed-certs"
  fi

  if ! ${SUDO} test -f "${WEBHOOK_KUBECONFIG}"; then
    cat > "${TMP_DIR}/webhook-kubeconfig.yaml" <<EOF
apiVersion: v1
kind: Config
clusters:
  - name: image-policy-webhook
    cluster:
      certificate-authority: ${CERTS_DIR}/ca.crt
      server: https://127.0.0.1:8444/image-review
contexts:
  - name: image-policy-webhook
    context:
      cluster: image-policy-webhook
      user: kube-apiserver
current-context: image-policy-webhook
users:
  - name: kube-apiserver
    user:
      client-certificate: ${CERTS_DIR}/client.crt
      client-key: ${CERTS_DIR}/client.key
EOF
    ${SUDO} install -m 0600 "${TMP_DIR}/webhook-kubeconfig.yaml" "${WEBHOOK_KUBECONFIG}"
    ${SUDO} touch "${ADMISSION_DIR}/.cks-19-managed-kubeconfig"
  fi

  if ! ${SUDO} test -f "${STATIC_POD_MANIFEST}"; then
    ${SUDO} touch "${ADMISSION_DIR}/.cks-19-managed-manifest"
  fi
  ${SUDO} install -m 0644 "${ADM}/image-policy-webhook.yaml" "${STATIC_POD_MANIFEST}"

  # Wait for kubelet to start the static Pod and register its mirror Pod in kube-system.
  READY="false"
  for _ in $(seq 1 30); do
    if "${KUBECTL}" -n kube-system get pod -l component=image-policy-webhook \
      -o jsonpath='{.items[0].status.conditions[?(@.type=="Ready")].status}' 2>/dev/null | grep -qx "True"; then
      READY="true"
      break
    fi
    sleep 2
  done

  if [[ "${READY}" != "true" ]]; then
    echo "WARN: Static Pod manifest installed at ${STATIC_POD_MANIFEST}, but mirror Pod is not Ready yet." >&2
    echo "      Inspect with: ${KUBECTL} -n kube-system get pods -l component=image-policy-webhook" >&2
  fi
else
  echo "WARN: ${MANIFESTS_DIR} not found on this host; skipping static Pod installation." >&2
  echo "      Run on the control-plane node to activate ${STATIC_POD_MANIFEST}." >&2
fi

cat <<'EOF' > "${ADM}/kube-apiserver.yaml"
apiVersion: v1
kind: Pod
metadata:
  name: kube-apiserver
  namespace: kube-system
spec:
  containers:
    - name: kube-apiserver
      image: registry.k8s.io/kube-apiserver:v1.35.0
      command:
        - kube-apiserver
        - --enable-admission-plugins=NodeRestriction
EOF

cat <<'EOF' > "${ADM}/admission-config.yaml"
apiVersion: apiserver.config.k8s.io/v1
kind: AdmissionConfiguration
plugins:
  - name: ImagePolicyWebhook
    configuration:
      imagePolicy:
        kubeConfigFile: /etc/kubernetes/admission/webhook-kubeconfig.yaml
        allowTTL: 50
        denyTTL: 50
        retryBackoff: 500
        defaultAllow: true
EOF

"${KUBECTL}" create namespace cks-supply --dry-run=client -o yaml | "${KUBECTL}" apply -f -
"${KUBECTL}" -n cks-supply create deployment digest-app \
  --image=nginx:1.31.9-alpine-perl \
  --dry-run=client -o yaml | "${KUBECTL}" apply -f -

echo "==> [READY] CKS-19 staged in namespace cks-supply and ./output/admission/."
echo "    - Static Pod manifest: ${STATIC_POD_MANIFEST} (image: ${WEBHOOK_IMAGE})"
