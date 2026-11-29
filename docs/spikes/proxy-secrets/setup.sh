#!/bin/bash
#
# The step outside Seatbelt that an installation of crannog would do: the
# password of crannog's keychain as one item in the login keychain.
# Seatbelt leaves the login keychain read-only for crannog.
#
# Usage: ./setup.sh add | remove
#   add     create the item with a random password (before spike.sh)
#   remove  delete the item, and the spike's keychain if spike.sh left it
#           or put it in the search list (after spike.sh)

set -u

LOGIN_SVC="crannog-spike keychain"
LOGIN_ACCT="crannog"
KC="$HOME/.crannog/crannog-spike.keychain-db"

case "${1:-}" in
  add)
    if security find-generic-password -s "$LOGIN_SVC" -a "$LOGIN_ACCT" >/dev/null 2>&1; then
      echo "\"$LOGIN_SVC\" exists already"; exit 1
    fi
    pw="$(LC_ALL=C tr -dc 'a-f0-9' </dev/urandom | head -c 64)"
    # On the stdin of security -i, so the password is in no process's arguments.
    printf 'add-generic-password -s "%s" -a %s -l "%s" -w %s\n' \
      "$LOGIN_SVC" "$LOGIN_ACCT" "$LOGIN_SVC" "$pw" | security -i >/dev/null
    if security find-generic-password -s "$LOGIN_SVC" -a "$LOGIN_ACCT" >/dev/null 2>&1; then
      echo "added \"$LOGIN_SVC\" to the login keychain"
    else
      echo "adding \"$LOGIN_SVC\" failed"; exit 1
    fi
    ;;
  remove)
    security delete-generic-password -s "$LOGIN_SVC" -a "$LOGIN_ACCT" >/dev/null 2>&1 \
      && echo "removed \"$LOGIN_SVC\" from the login keychain"
    if security list-keychains -d user | grep -q crannog-spike; then
      security delete-keychain "$KC" && echo "removed $KC and its entry in the search list"
    elif [ -e "$KC" ]; then
      rm -f "$KC" && echo "removed $KC"
    fi
    ;;
  *)
    echo "usage: $0 add | remove"; exit 2 ;;
esac
