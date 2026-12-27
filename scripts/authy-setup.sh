#!/usr/bin/env bash
# Creates what the ERP needs in IMS Authy: the scopes, the groups and the client.
# Usage: scripts/authy-setup.sh [options]            show what would change
#        scripts/authy-setup.sh --apply [options]    change it
#   --context NAME       the authyctl sign-in to use (default: the current one)
#   --tenant NAME        the IMS Authy tenant (default: the one of the account)
#   --redirect-uri URL   https://<erp>/api/v1/auth/authy/callback, for the client
#   --secret-file FILE   where the secret of a new client is written (default: authy-client.json)
#   --client NAME        name of the client (default: IMS ERP)
# It only adds and never removes: groups keep scopes that you added to them. It can be
# repeated, for example after an update of the ERP that brings new permissions.
# It needs authyctl, jq and an account with the scopes user_management, client_management
# and admin. The list of groups is internal/auth/groups.json.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
GROUPS_FILE="$ROOT/internal/auth/groups.json"
SCOPES_FILE="$ROOT/api/scopes.json"
APPLY=false REDIRECT="" SECRET_FILE="authy-client.json" CLIENT="IMS ERP" OPTIONS=()
while [ $# -gt 0 ]; do
    case "$1" in
        --apply) APPLY=true; shift ;;
        --context | --tenant) OPTIONS+=("$1" "${2:?}"); shift 2 ;;
        --redirect-uri) REDIRECT="${2:?}"; shift 2 ;;
        --secret-file) SECRET_FILE="${2:?}"; shift 2 ;;
        --client) CLIENT="${2:?}"; shift 2 ;;
        -h | --help) sed -n '2,15s/^# \{0,1\}//p' "$0"; exit ;;
        *) echo "Unknown option $1, see --help" >&2; exit 2 ;;
    esac
done
authy() { "${AUTHYCTL:-authyctl}" "$@" ${OPTIONS[@]+"${OPTIONS[@]}"}; }
read_list() { authy "$1" list -o json | jq 'if type == "array" then . else (.items // .data // []) end'; }

CHANGES=0
# change DESCRIPTION COMMAND...
change() {
    CHANGES=$((CHANGES + 1))
    if $APPLY; then
        echo "+ $1"
        local answer
        if ! answer="$("${@:2}" 2>&1 >/dev/null)"; then
            echo "$answer" >&2
            echo "Stopped. What was done stays; repeat the command to continue." >&2
            exit 1
        fi
    else
        echo "would: $1"
    fi
}
# scopes that are in the first JSON list and not in the second
missing() { jq -rn --argjson want "$1" --argjson have "$2" '($want - $have) | join(",")'; }
both() { jq -rn --argjson a "$1" --argjson b "$2" '$a + ($b - $a) | join(",")'; }

authy whoami
echo
have_scopes="$(read_list scope)"
have_groups="$(read_list group)"
have_clients="$(read_list client)"

while IFS=$'\t' read -r name title; do
    if ! jq -e --arg name "$name" 'any(.[]; .name == $name)' <<<"$have_scopes" >/dev/null; then
        change "create the scope $name ($title)" authy scope create --name "$name" --display-name "$title" --category erp
    fi
done < <(jq -r 'to_entries[] | [.key, .value] | @tsv' "$SCOPES_FILE")

while IFS=$'\t' read -r name description want; do
    group="$(jq -c --arg name "$name" '[.[] | select(.name == $name)][0] // empty' <<<"$have_groups")"
    if [ -z "$group" ]; then
        change "create the group $name" authy group create --name "$name" --description "$description" --scope "$(jq -r 'join(",")' <<<"$want")"
        continue
    fi
    have="$(jq -c '.scopes // []' <<<"$group")"
    add="$(missing "$want" "$have")"
    if [ -n "$add" ]; then
        change "add to the group $name: $add" authy group update "$(jq -r '.id' <<<"$group")" --scope "$(both "$have" "$want")"
    fi
done < <(jq -r 'to_entries[] | [.key, .value.description, (.value.scopes | tojson)] | join("\t")' "$GROUPS_FILE")

want="$(jq -c '["openid", "profile", "email"] + keys_unsorted' "$SCOPES_FILE")"
client="$(jq -c --arg name "$CLIENT" '[.[] | select(.name == $name)][0] // empty' <<<"$have_clients")"
if [ -z "$client" ]; then
    if [ -z "$REDIRECT" ]; then
        echo "The client \"$CLIENT\" does not exist. Give --redirect-uri to create it." >&2
        exit 2
    fi
    if $APPLY && [ -e "$SECRET_FILE" ]; then
        echo "$SECRET_FILE exists already, choose another --secret-file" >&2
        exit 1
    fi
    create_client() {
        (umask 077; authy client create --name "$CLIENT" --description "ERP sign-in" --redirect-uri "$REDIRECT" \
            --grant-type authorization_code,refresh_token --scope "$(jq -r 'join(",")' <<<"$want")" -o json >"$SECRET_FILE")
    }
    change "create the client $CLIENT for $REDIRECT" create_client
    if $APPLY; then
        echo "  Its ID and secret are in $SECRET_FILE. Put them in the secret of the ERP, then delete the file."
    fi
else
    id="$(jq -r '.id' <<<"$client")"
    have="$(jq -c '.scopes // []' <<<"$client")"
    add="$(missing "$want" "$have")"
    [ -z "$add" ] || change "let the client $CLIENT ask for: $add" authy client update "$id" --scope "$(both "$have" "$want")"
    have="$(jq -c '.redirect_uris // []' <<<"$client")"
    if [ -n "$REDIRECT" ] && [ -n "$(missing "[\"$REDIRECT\"]" "$have")" ]; then
        change "add the address $REDIRECT to the client $CLIENT" authy client update "$id" --redirect-uri "$(both "$have" "[\"$REDIRECT\"]")"
    fi
fi

echo
if [ "$CHANGES" -eq 0 ]; then
    echo "Nothing to change."
elif $APPLY; then
    echo "Done, $CHANGES changes."
else
    echo "$CHANGES changes. Nothing was changed; repeat with --apply to make them."
fi
