#!/bin/bash
#
# Spike: secrets for the proxy, kept in a keychain of crannog's own on the
# host and in a tmpfs in the proxy container.
#
# Runs in Seatbelt with spike.sb, the rules of crannog's profile, and fails
# otherwise; see README.md for the command. ./setup.sh add must have put the
# keychain's password into the login keychain first: in Seatbelt, the login
# keychain is read-only.
#
# Verifies on macOS 26 / Apple Silicon:
#   1. Proxy: a tmpfs in the proxy container, under the read-only mount of
#      /etc/iron-proxy; secrets written through container exec on stdin;
#      iron-proxy 0.61.0 reading them; require_tls; rotation; a restart
#      empties the tmpfs; nothing reaches the host's disk.
#   2. Keychain through /usr/bin/security only (no cgo), in Seatbelt: the
#      login keychain read-only; a keychain of its own in ~/.crannog with the
#      password from the login keychain, outside the search list; values kept
#      out of argv; listing without values; deleting by id; silent unlock
#      after a lock.
#   3. (--after-reboot) Silent unlock after a reboot or logout.
#
# Watch for macOS dialogs while it runs: the "invisible" keychain is only
# confirmed if none appears. The script asks at the end.
#
# All names start with crannog-spike; it writes one file in ~/.crannog,
# crannog-spike.keychain-db, and removes it again. Values are random test
# values.
#
# Run directly on the Mac (not inside a macOS VM: no nested virtualization).
# Usage: sandbox-exec ... ./spike.sh [--keep | --after-reboot]
#   --keep          leave the proxy and the keychain for poking, or for
#                   --after-reboot
#   --after-reboot  after --keep and a reboot: unlock silently, read, clean up

set -u

P="crannog-spike-secrets"
IRON="docker.io/ironsh/iron-proxy:0.61.0@sha256:973b7adf44a12ded3b58cf67af35a80a8304d82bef0fb943e6467fe4f4020573"
CLIENT="docker.io/library/alpine:3.20"
CA_NAME="crannog spike CA"
MGMT_KEY="spike-management-key"
PLACEHOLDER="proxy-github"

KC="$HOME/.crannog/crannog-spike.keychain-db"
LOGIN_SVC="crannog-spike keychain"
LOGIN_ACCT="crannog"
SVC="crannog-spike"
RID="0123abcd"      # a repository id
RID2="4567ef01"     # another repository, must survive deleting RID

KEEP=0
AFTER_REBOOT=0
case "${1:-}" in
  --keep) KEEP=1 ;;
  --after-reboot) AFTER_REBOOT=1 ;;
esac

PASS=0
FAIL=0
WORK="$(mktemp -d -t crannog-spike-secrets)"

say()  { printf '\n\033[1m== %s\033[0m\n' "$*"; }
info() { printf '   info: %s\n' "$*"; }

# check <description> <expect: ok|fail> <command...>
check() {
  desc="$1"; expect="$2"; shift 2
  if "$@" >"$WORK/last.log" 2>&1; then got=ok; else got=fail; fi
  if [ "$got" = "$expect" ]; then
    PASS=$((PASS + 1)); printf '   \033[32mPASS\033[0m %s\n' "$desc"
  else
    FAIL=$((FAIL + 1)); printf '   \033[31mFAIL\033[0m %s (expected %s, got %s)\n' "$desc" "$expect" "$got"
    sed 's/^/        /' "$WORK/last.log" | tail -5
  fi
}

# probe <description> <command...>: reports a finding, no expectation.
probe() {
  desc="$1"; shift
  if "$@" >/dev/null 2>&1; then
    printf '   \033[33mFIND\033[0m %s? yes\n' "$desc"
  else
    printf '   \033[33mFIND\033[0m %s? no\n' "$desc"
  fi
}

# timed <description> <command...>: runs it and reports the seconds it took.
# A dialog waiting for a click shows up as a long time.
timed() {
  desc="$1"; shift
  start=$SECONDS
  "$@" >/dev/null 2>&1
  info "$desc took $((SECONDS - start))s"
}

random() { LC_ALL=C tr -dc 'a-f0-9' </dev/urandom | head -c "$1"; }
hex()    { printf '%s' "$1" | xxd -p | tr -d '\n'; }

# sec <command line>: runs one security command read from stdin (security -i),
# so passwords and values never appear in a process's arguments.
sec() { printf '%s\n' "$1" | security -i >/dev/null 2>&1; }

# --- Keychain helpers -----------------------------------------------------------

login_password() { security find-generic-password -s "$LOGIN_SVC" -a "$LOGIN_ACCT" -w; }

unlock_silently() {
  pw="$(login_password)" || return 1
  sec "unlock-keychain -p $pw \"$KC\""
}

# value <service> <account>
value() { security find-generic-password -s "$1" -a "$2" -w "$KC"; }

# value_g <service> <account>: the value from the output of -g, which is
# either password: "<text>" or, for values that are not printable,
# password: 0x<hex>  "<text>". -w prints the hex alone, which cannot be told
# apart from a value that is hex itself.
value_g() {
  line="$(security find-generic-password -s "$1" -a "$2" -g "$KC" 2>&1 >/dev/null | sed -n 's/^password: //p')"
  case "$line" in
    0x*) h="${line%% *}"; printf '%s' "${h#0x}" | xxd -r -p ;;
    \"*) v="${line#\"}"; printf '%s' "${v%\"}" ;;
    *) return 1 ;;
  esac
}

# equals <expected> <command...>
equals() { exp="$1"; shift; got="$("$@")" && [ "$got" = "$exp" ]; }

# services_of <id>: the service/account pairs whose service carries <id>,
# read from the keychain's attributes (never its values).
services_of() {
  security dump-keychain "$KC" | awk -v id="$1" '
    /"svce"<blob>=/ { s = $0; sub(/.*"svce"<blob>="/, "", s); sub(/"$/, "", s) }
    /"acct"<blob>=/ { a = $0; sub(/.*"acct"<blob>="/, "", a); sub(/"$/, "", a) }
    /^keychain: / && s != "" { if (index(s, id)) print s "\t" a; s = ""; a = "" }
    END { if (s != "" && index(s, id)) print s "\t" a }'
}

delete_id() {
  services_of "$1" >"$WORK/delete.tsv" || return 1
  while IFS="$(printf '\t')" read -r s a; do
    security delete-generic-password -s "$s" -a "$a" "$KC" >/dev/null || return 1
  done <"$WORK/delete.tsv"
}

# The login item stays: ./setup.sh remove deletes it, outside Seatbelt.
remove_keychain() {
  security delete-keychain "$KC" >/dev/null 2>&1
  rm -f "$KC"
}

remove_containers() {
  container delete --force "$P-proxy" "$P-client" >/dev/null 2>&1
}

cleanup() {
  if [ "$KEEP" = 1 ]; then
    say "Kept. Reboot and run it with --after-reboot, or clean up with:"
    echo "   container delete --force $P-proxy $P-client"
    echo "   rm -rf $WORK"
    echo "   ./setup.sh remove   # outside Seatbelt: login item and keychain"
    return
  fi
  remove_containers
  remove_keychain
  rm -rf "$WORK"
  echo "   Remove the login item outside Seatbelt: ./setup.sh remove"
}
# Until the checks below pass, nothing but the work dir is removed.
trap 'rm -rf "$WORK"' EXIT

wait_for() {
  i=0
  while ! "$@" >/dev/null 2>&1 && [ $i -lt 60 ]; do sleep 1; i=$((i + 1)); done
  "$@" >/dev/null 2>&1
}

ask_dialogs() {
  printf '\n   Did a macOS dialog appear (password, "allow access")? [y/N] '
  read -r answer
  case "$answer" in
    y|Y) FAIL=$((FAIL + 1)); printf '   \033[31mFAIL\033[0m a dialog appeared: note when and what it asked\n' ;;
    *)   PASS=$((PASS + 1)); printf '   \033[32mPASS\033[0m no dialog\n' ;;
  esac
}

# --- Seatbelt -----------------------------------------------------------------------

# Like crannog's self-test (ADR 0030): writing to the home directory must fail.
SANDBOX_CHECK="$HOME/.crannog-sandbox-check"
if ( : >"$SANDBOX_CHECK" ) 2>/dev/null; then
  rm -f "$SANDBOX_CHECK"
  echo "Not in Seatbelt: run it with sandbox-exec, see README.md"; exit 1
fi
[ -d "$HOME/.crannog" ] || { echo "$HOME/.crannog does not exist"; exit 1; }
security find-generic-password -s "$LOGIN_SVC" -a "$LOGIN_ACCT" >/dev/null 2>&1 \
  || { echo "Run ./setup.sh add first, outside Seatbelt"; exit 1; }

# --- 3. After a reboot ------------------------------------------------------------

if [ "$AFTER_REBOOT" = 1 ]; then
  say "3. After a reboot or logout (in Seatbelt)"
  [ -f "$KC" ] || { echo "Run it with --keep first"; exit 1; }
  trap cleanup EXIT
  timed "reading the password from the login keychain" login_password
  check "keychain password readable from the login keychain" ok login_password
  check "unlock crannog's keychain silently" ok unlock_silently
  check "global secret readable after unlock" ok sh -c "[ -n \"\$(security find-generic-password -s '$SVC global' -a github-token -w '$KC')\" ]"
  ask_dialogs
  say "Summary: $PASS passed, $FAIL failed"
  exit 0
fi

# --- Preconditions --------------------------------------------------------------

say "Preconditions (in Seatbelt)"
[ "$(uname -m)" = "arm64" ] || { echo "Apple Silicon required"; exit 1; }
major="$(sw_vers -productVersion | cut -d. -f1)"
[ "$major" -ge 26 ] || { echo "macOS 26 required (found $(sw_vers -productVersion))"; exit 1; }
command -v container >/dev/null || { echo "container CLI not found"; exit 1; }
info "$(container --version 2>&1 | head -1), macOS $(sw_vers -productVersion)"
container system status >/dev/null 2>&1 || { echo "Run 'container system start' first"; exit 1; }
[ -e "$KC" ] && { echo "$KC exists: clean up a kept run first (see --keep)"; exit 1; }
remove_containers
trap cleanup EXIT
echo "   Watch for macOS dialogs from now on."

# --- 1. Proxy: secrets in a tmpfs -------------------------------------------------

say "1. Proxy: secrets in a tmpfs"
SECRET="real-$(random 24)"
SECRET_ROTATED="rotated-$(random 24)"
mkdir -p "$WORK/ca" "$WORK/proxy/secrets"

check "pull iron-proxy 0.61.0 pinned by digest" ok container image pull "$IRON"
check "pull the client image" ok container image pull "$CLIENT"
probe "container run documents --tmpfs" sh -c 'container run --help 2>&1 | grep -q -- --tmpfs'
check "generate a CA" ok \
  container run --rm -v "$WORK/ca:/out" "$IRON" generate-ca -outdir /out -name "$CA_NAME"
cp "$WORK/ca/ca.crt" "$WORK/ca/ca.key" "$WORK/proxy/"

# No heredoc: bash writes its temporary file outside the allowed places.
{
  printf '%s\n' "dns:"
  printf '%s\n' "  enabled: false"
  printf '%s\n' "proxy:"
  printf '%s\n' "  tunnel_listen: \":8080\""
  printf '%s\n' "tls:"
  printf '%s\n' "  mode: mitm"
  printf '%s\n' "  ca_cert: /etc/iron-proxy/ca.crt"
  printf '%s\n' "  ca_key: /etc/iron-proxy/ca.key"
  printf '%s\n' "metrics:"
  printf '%s\n' "  listen: \"127.0.0.1:9090\""
  printf '%s\n' "management:"
  printf '%s\n' "  listen: \"127.0.0.1:9092\""
  printf '%s\n' "transforms:"
  printf '%s\n' "  - name: allowlist"
  printf '%s\n' "    config:"
  printf '%s\n' "      domains: [\"postman-echo.com\"]"
  printf '%s\n' "  - name: secrets"
  printf '%s\n' "    config:"
  printf '%s\n' "      secrets:"
  printf '%s\n' "        - source: { type: file, path: /etc/iron-proxy/secrets/github-token }"
  printf '%s\n' "          replace:"
  printf '%s\n' "            proxy_value: $PLACEHOLDER"
  printf '%s\n' "            match_headers: [Authorization]"
  printf '%s\n' "          rules:"
  printf '%s\n' "            - host: postman-echo.com"
  printf '%s\n' "              require_tls: true"
  printf '%s\n' "log:"
  printf '%s\n' "  level: info"
} >"$WORK/proxy/iron-proxy.yaml"

check "start the proxy: /etc/iron-proxy read-only, a tmpfs on secrets/" ok \
  container run -d --name "$P-proxy" --network default \
    --volume "$WORK/proxy:/etc/iron-proxy:ro" --tmpfs /etc/iron-proxy/secrets \
    --env "IRON_MANAGEMENT_API_KEY=$MGMT_KEY" \
    "$IRON" -config /etc/iron-proxy/iron-proxy.yaml
check "proxy healthy" ok wait_for \
  container exec "$P-proxy" wget -q -O /dev/null http://127.0.0.1:9090/healthz
info "mount: $(container exec "$P-proxy" grep ' /etc/iron-proxy/secrets ' /proc/mounts 2>&1)"
check "secrets/ is a tmpfs" ok \
  container exec "$P-proxy" sh -c 'grep -q "^tmpfs /etc/iron-proxy/secrets " /proc/mounts'
check "/etc/iron-proxy stays read-only" fail \
  container exec "$P-proxy" touch /etc/iron-proxy/probe

reload() {
  container exec "$P-proxy" wget -q -O - --post-data='' \
    --header "Authorization: Bearer $MGMT_KEY" http://127.0.0.1:9092/v1/reload
}

# write_secret <name> <value>: through stdin, atomic, readable by root only.
write_secret() {
  printf '%s' "$2" | container exec --interactive "$P-proxy" sh -c \
    "umask 077 && cat > /etc/iron-proxy/secrets/.$1.tmp && mv /etc/iron-proxy/secrets/.$1.tmp /etc/iron-proxy/secrets/$1"
}

check "write a secret through container exec on stdin" ok write_secret github-token "$SECRET"
info "in the proxy: $(container exec "$P-proxy" ls -l /etc/iron-proxy/secrets/ 2>&1 | tail -1)"
check "the host's secrets/ stays empty" ok sh -c "[ -z \"\$(ls -A '$WORK/proxy/secrets')\" ]"
check "the value is nowhere in the host's work dir" fail grep -r -q "$SECRET" "$WORK"
check "reload" ok reload

PROXY_IP="$(container exec "$P-proxy" ip -4 -o addr | awk '$2 != "lo" {print $4}' | cut -d/ -f1 | head -1)"
info "proxy IP: ${PROXY_IP:-<unknown>}"
check "start a client" ok \
  container run -d --name "$P-client" --network default -v "$WORK/ca:/ca:ro" \
    "$CLIENT" sleep 3600
check "install curl in the client" ok container exec "$P-client" apk add --no-cache curl

# request <scheme>: what postman-echo saw.
request() {
  container exec "$P-client" curl -sS -m 20 -x "http://$PROXY_IP:8080" --cacert /ca/ca.crt \
    -H "Authorization: Bearer $PLACEHOLDER" "$1://postman-echo.com/headers"
}
has() { request "$1" | grep -q -- "$2"; }

check "HTTPS: the placeholder is swapped for the secret" ok has https "$SECRET"
check "plain HTTP (require_tls): the secret is not sent" fail has http "$SECRET"
check "plain HTTP (require_tls): the placeholder stays" ok has http "$PLACEHOLDER"

write_secret github-token "$SECRET_ROTATED" >/dev/null 2>&1
reload >/dev/null 2>&1
check "rotation: rewritten secret used after reload" ok has https "$SECRET_ROTATED"

check "stop the proxy" ok container stop "$P-proxy"
check "start it again" ok container start "$P-proxy"
check "proxy healthy again" ok wait_for \
  container exec "$P-proxy" wget -q -O /dev/null http://127.0.0.1:9090/healthz
check "the tmpfs is empty after a restart" ok \
  container exec "$P-proxy" sh -c '[ -z "$(ls -A /etc/iron-proxy/secrets)" ]'
PROXY_IP="$(container exec "$P-proxy" ip -4 -o addr | awk '$2 != "lo" {print $4}' | cut -d/ -f1 | head -1)"
check "without the file, the secret is not sent" fail has https "$SECRET_ROTATED"
info "proxy log on the missing file: $(container logs "$P-proxy" 2>&1 | grep -i 'secret' | tail -1 | cut -c1-200)"

# --- 2. Keychain ------------------------------------------------------------------

say "2. Keychain of its own in ~/.crannog, through /usr/bin/security, in Seatbelt"
PROBE_SVC="crannog-spike probe"
sec "add-generic-password -s \"$PROBE_SVC\" -a $LOGIN_ACCT -w probe"
if security find-generic-password -s "$PROBE_SVC" -a "$LOGIN_ACCT" >/dev/null 2>&1; then
  printf '   \033[33mFIND\033[0m writing to the login keychain in Seatbelt works (through securityd?)\n'
  security delete-generic-password -s "$PROBE_SVC" -a "$LOGIN_ACCT" >/dev/null 2>&1 \
    || info "could not delete \"$PROBE_SVC\" again: remove it in Keychain Access"
else
  printf '   \033[33mFIND\033[0m writing to the login keychain in Seatbelt fails, as intended\n'
fi

SEARCH_BEFORE="$(security list-keychains -d user)"
info "search list: $(printf '%s' "$SEARCH_BEFORE" | tr -d ' ' | tr '\n' ' ')"
timed "reading the password from the login keychain" login_password
check "password readable from the login keychain" ok login_password
KCPW="$(login_password)"

check "create the keychain, password on stdin" ok sec "create-keychain -p $KCPW \"$KC\""
check "keychain file exists in ~/.crannog" ok test -f "$KC"
info "files in ~/.crannog: $(ls -A "$HOME/.crannog" | grep crannog-spike | tr '\n' ' ')"
check "search list unchanged (create-keychain cannot write it in Seatbelt)" ok \
  test "$(security list-keychains -d user)" = "$SEARCH_BEFORE"
info "settings when created: $(security show-keychain-info "$KC" 2>&1 | sed 's/.*keychain-db//')"
check "no auto-lock (no timeout, not on sleep)" ok security set-keychain-settings "$KC"
info "settings now: $(security show-keychain-info "$KC" 2>&1 | sed 's/.*keychain-db//')"

# Values with characters that break naive quoting.
SECRET_GLOBAL="glob al'\"\$x\\ ü-$(random 8)"
SECRET_REPO="repo-$(random 16)"
SECRET_CRANNOG="crannog-$(random 16)"
SECRET_OTHER="other-$(random 16)"
SECRET_UPDATED="updated-$(random 16)"

# add <service> <account> <label> <value>: the value as hex, on stdin.
add() { sec "add-generic-password -U -s \"$1\" -a \"$2\" -l \"$3\" -X $(hex "$4") \"$KC\""; }

check "add global secret (hex on stdin)" ok \
  add "$SVC global" github-token "github-token" "$SECRET_GLOBAL"
check "add repository secret" ok \
  add "$SVC repository $RID" github-token "github-token (~/code/acme/shop)" "$SECRET_REPO"
check "add crannog secret" ok \
  add "$SVC crannog $RID/feature-x" github-token "github-token (~/code/acme/shop, feature/x)" "$SECRET_CRANNOG"
check "add a secret of another repository" ok \
  add "$SVC repository $RID2" npm-token "npm-token (~/code/acme/api)" "$SECRET_OTHER"
info "-w prints the global value as: $(value "$SVC global" github-token)"
info "-w prints an ASCII value as: $(value "$SVC crannog $RID/feature-x" github-token)"
check "global value round-trips exactly through -g (quotes, spaces, umlaut)" ok \
  equals "$SECRET_GLOBAL" value_g "$SVC global" github-token
check "ASCII value round-trips through -g" ok \
  equals "$SECRET_CRANNOG" value_g "$SVC crannog $RID/feature-x" github-token
check "crannog value round-trips" ok equals "$SECRET_CRANNOG" value "$SVC crannog $RID/feature-x" github-token
check "add -U replaces a value" ok add "$SVC repository $RID" github-token "github-token (~/code/acme/shop)" "$SECRET_UPDATED"
check "replaced value read back" ok equals "$SECRET_UPDATED" value "$SVC repository $RID" github-token
check "not found through the search list" fail \
  security find-generic-password -s "$SVC global" -a github-token

security dump-keychain "$KC" >"$WORK/dump.txt" 2>&1
timed "listing the keychain" security dump-keychain "$KC"
check "listing shows services and accounts" ok grep -q "\"svce\"<blob>=\"$SVC crannog $RID/feature-x\"" "$WORK/dump.txt"
check "listing shows no values" fail grep -q -e "$SECRET_REPO" -e "$SECRET_UPDATED" -e "$SECRET_CRANNOG" -e "$SECRET_OTHER" "$WORK/dump.txt"
info "items of $RID: $(services_of "$RID" | tr '\t\n' ': ')"

check "delete all items of repository $RID" ok delete_id "$RID"
check "repository item gone" fail value "$SVC repository $RID" github-token
check "crannog item of that repository gone" fail value "$SVC crannog $RID/feature-x" github-token
check "other repository untouched" ok equals "$SECRET_OTHER" value "$SVC repository $RID2" npm-token
check "global untouched" ok equals "$SECRET_GLOBAL" value_g "$SVC global" github-token

check "lock the keychain" ok security lock-keychain "$KC"
timed "silent unlock" unlock_silently
check "unlocked silently with the password from the login keychain" ok \
  equals "$SECRET_OTHER" value "$SVC repository $RID2" npm-token

ask_dialogs

# --- Summary ----------------------------------------------------------------------

say "Summary: $PASS passed, $FAIL failed"
echo "   Images kept for faster reruns. Remove with:"
echo "   container image delete $IRON $CLIENT"
