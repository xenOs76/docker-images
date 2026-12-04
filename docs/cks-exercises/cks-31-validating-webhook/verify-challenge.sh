#!/usr/bin/env bash
set -euo pipefail

KUBECTL="${KUBECTL:-kubectl}"
SYSTEM_NS="cks-vwc-system"
APP_NS="cks-vwc-app"
SERVICE="validating-webhook"
WEBHOOK_CONFIG="cks-vwc-pod-policy.os76.xyz"
FAILURES=0

pass() { echo -e "\033[0;32m[PASS]\033[0m $*"; }
fail() { echo -e "\033[0;31m[FAIL]\033[0m $*"; FAILURES=$((FAILURES + 1)); }

# 1. Webhook Deployment readiness and policy args
DEPLOY_JSON="$("${KUBECTL}" -n "${SYSTEM_NS}" get deployment "${SERVICE}" -o json 2>/dev/null || echo "")"
if [[ -z "${DEPLOY_JSON}" ]]; then
  fail "Subtask 1: Deployment '${SERVICE}' missing in namespace '${SYSTEM_NS}'"
else
  DEPLOY_RES="$(python3 -c '
import json, sys

dep = json.loads(sys.stdin.read())
status = dep.get("status") or {}
ready = int(status.get("readyReplicas") or 0)
avail = int(status.get("availableReplicas") or 0)
errors = []
if ready < 1 or avail < 1:
    errors.append(f"deployment not ready (ready={ready}, available={avail})")

containers = dep.get("spec", {}).get("template", {}).get("spec", {}).get("containers") or []
if not containers:
    errors.append("no containers in deployment")
else:
    c = containers[0]
    args = c.get("args") or []
    env = {e.get("name"): str(e.get("value", "")) for e in (c.get("env") or []) if isinstance(e, dict)}

    def get_flag(name, env_key):
        prefix = f"--{name}="
        for i, a in enumerate(args):
            if a.startswith(prefix):
                return a[len(prefix):]
            if a == f"--{name}" and i + 1 < len(args):
                return args[i + 1]
        return env.get(env_key, "")

    req_labels = {x.strip() for x in get_flag("required-labels", "REQUIRED_LABELS").split(",") if x.strip()}
    if not {"app.kubernetes.io/name", "team"}.issubset(req_labels):
        errors.append(f"--required-labels missing app.kubernetes.io/name or team (got {sorted(req_labels)})")

    disallow_latest = get_flag("disallow-latest-tag", "DISALLOW_LATEST_TAG").strip().lower()
    if disallow_latest not in ("true", "1", "yes"):
        errors.append(f"--disallow-latest-tag must be true (got {disallow_latest!r})")

    registries = {x.strip().rstrip("/") for x in get_flag("allowed-registries", "ALLOWED_REGISTRIES").split(",") if x.strip()}
    if not {"ghcr.io/xenos76", "registry.k8s.io"}.issubset(registries):
        errors.append(f"--allowed-registries missing ghcr.io/xenos76 or registry.k8s.io (got {sorted(registries)})")

print("OK" if not errors else "ERR:" + "; ".join(errors))
' <<< "${DEPLOY_JSON}")"
  if [[ "${DEPLOY_RES}" == "OK" ]]; then
    pass "Subtask 1: Deployment '${SYSTEM_NS}/${SERVICE}' is ready with hardened policy flags"
  else
    fail "Subtask 1: ${DEPLOY_RES#ERR:}"
  fi
fi

# 2. ValidatingWebhookConfiguration spec check
VWC_JSON="$("${KUBECTL}" get validatingwebhookconfiguration "${WEBHOOK_CONFIG}" -o json 2>/dev/null || echo "")"
if [[ -z "${VWC_JSON}" ]]; then
  fail "Subtask 2: ValidatingWebhookConfiguration '${WEBHOOK_CONFIG}' not found"
else
  VWC_RES="$(python3 -c '
import json, sys

vwc = json.loads(sys.stdin.read())
webhooks = vwc.get("webhooks") or []
if not webhooks:
    print("ERR:webhooks list is empty")
    sys.exit(0)

wh = webhooks[0]
errors = []

if "v1" not in (wh.get("admissionReviewVersions") or []):
    errors.append("admissionReviewVersions must include v1")
side_effects = wh.get("sideEffects")
if side_effects != "None":
    errors.append(f"sideEffects is {side_effects!r}, expected None")
failure_policy = wh.get("failurePolicy")
if failure_policy != "Fail":
    errors.append(f"failurePolicy is {failure_policy!r}, expected Fail")

cc = wh.get("clientConfig") or {}
svc = cc.get("service") or {}
svc_ns = svc.get("namespace")
if svc_ns != "cks-vwc-system":
    errors.append(f"clientConfig.service.namespace is {svc_ns!r}, expected cks-vwc-system")
svc_name = svc.get("name")
if svc_name != "validating-webhook":
    errors.append(f"clientConfig.service.name is {svc_name!r}, expected validating-webhook")
svc_path = svc.get("path")
if svc_path != "/validate":
    errors.append(f"clientConfig.service.path is {svc_path!r}, expected /validate")
svc_port = svc.get("port")
if int(svc_port or 443) != 443:
    errors.append(f"clientConfig.service.port is {svc_port!r}, expected 443")
if not (cc.get("caBundle") or "").strip():
    errors.append("clientConfig.caBundle is empty")

rules = wh.get("rules") or []
pod_rule = False
for r in rules:
    ops = set(r.get("operations") or [])
    res = set(r.get("resources") or [])
    if {"CREATE", "UPDATE"}.issubset(ops) and ("pods" in res or "*" in res):
        pod_rule = True
        break
if not pod_rule:
    errors.append("rules must intercept CREATE and UPDATE on pods")

ns_sel = wh.get("namespaceSelector") or {}
match_labels = ns_sel.get("matchLabels") or {}
match_exprs = ns_sel.get("matchExpressions") or []
if match_labels.get("admission.os76.xyz/enforce") != "true":
    has_expr = any(
        e.get("key") == "admission.os76.xyz/enforce"
        and e.get("operator") == "In"
        and "true" in (e.get("values") or [])
        for e in match_exprs
    )
    if not has_expr:
        errors.append("namespaceSelector must target admission.os76.xyz/enforce=true")

print("OK" if not errors else "ERR:" + "; ".join(errors))
' <<< "${VWC_JSON}")"
  if [[ "${VWC_RES}" == "OK" ]]; then
    pass "Subtask 2: ValidatingWebhookConfiguration '${WEBHOOK_CONFIG}' is properly configured"
  else
    fail "Subtask 2: ${VWC_RES#ERR:}"
  fi
fi

# 3. Live admission tests via --dry-run=server in cks-vwc-app (audit-only mode: allowed with Warning)
check_audit_warning() {
  local label="$1"
  local expected_pattern="$2"
  shift 2
  local out rc=0
  out="$("$@" 2>&1)" || rc=$?
  if [[ "${rc}" -ne 0 ]]; then
    fail "${label}: Pod was DENIED (exit ${rc}); expected ALLOWED with audit-only warning"
  elif grep -q "Warning: audit-only:" <<< "${out}" && grep -qE "${expected_pattern}" <<< "${out}"; then
    pass "${label}: Pod was ALLOWED with audit-only warning"
  else
    fail "${label}: Pod was ALLOWED but missing expected audit-only warning (got: ${out})"
  fi
}

check_audit_warning "Subtask 3a (missing required label 'team')" "missing required label" \
  "${KUBECTL}" -n "${APP_NS}" run cks-vwc-missing-label \
  --image=registry.k8s.io/pause:3.10 \
  -l app.kubernetes.io/name=demo \
  --dry-run=server

check_audit_warning "Subtask 3b (':latest' image tag)" "non-latest tag" \
  "${KUBECTL}" -n "${APP_NS}" run cks-vwc-latest \
  --image=registry.k8s.io/pause:latest \
  -l app.kubernetes.io/name=demo,team=sec \
  --dry-run=server

check_audit_warning "Subtask 3c (untagged image)" "non-latest tag" \
  "${KUBECTL}" -n "${APP_NS}" run cks-vwc-untagged \
  --image=registry.k8s.io/pause \
  -l app.kubernetes.io/name=demo,team=sec \
  --dry-run=server

check_audit_warning "Subtask 3d (disallowed registry 'docker.io')" "not from an allowed registry" \
  "${KUBECTL}" -n "${APP_NS}" run cks-vwc-bad-registry \
  --image=docker.io/library/nginx:1.27 \
  -l app.kubernetes.io/name=demo,team=sec \
  --dry-run=server

COMPLIANT_OUT="$("${KUBECTL}" -n "${APP_NS}" run cks-vwc-compliant \
  --image=registry.k8s.io/pause:3.10 \
  -l app.kubernetes.io/name=demo,team=sec \
  --dry-run=server 2>&1)" && COMPLIANT_RC=0 || COMPLIANT_RC=$?
if [[ "${COMPLIANT_RC}" -eq 0 ]] && ! grep -q "Warning: audit-only:" <<< "${COMPLIANT_OUT}"; then
  pass "Subtask 3e: Compliant Pod (registry.k8s.io/pause:3.10 with required labels) was ADMITTED without warnings"
else
  fail "Subtask 3e: Compliant Pod failed or emitted unexpected warning (rc=${COMPLIANT_RC}, out=${COMPLIANT_OUT})"
fi

# 4. Safety check: kube-system must not be intercepted
SAFETY_OUT="$("${KUBECTL}" -n kube-system run cks-vwc-safety-probe \
  --image=nginx:latest \
  --dry-run=server 2>&1)" && SAFETY_RC=0 || SAFETY_RC=$?
if [[ "${SAFETY_RC}" -eq 0 ]] && ! grep -q "Warning: audit-only:" <<< "${SAFETY_OUT}"; then
  pass "Safety check: kube-system is excluded from webhook interception"
else
  fail "Safety check: kube-system Pod was blocked or warned — check namespaceSelector! (out=${SAFETY_OUT})"
fi

[[ "${FAILURES}" -eq 0 ]]

