#!/system/bin/sh
MODDIR=${0%/*}
TS=/data/adb/tailscale
BH=/data/adb/modules/bindhosts
until [ "$(getprop sys.boot_completed)" = 1 ]; do sleep 1; done
mkdir -p "$TS" && chmod 700 "$TS"
enabled() { [ -d "$1" ] && [ ! -f "$1/disable" ] && [ ! -f "$1/remove" ]; }

# Pick the hosts file netd reads. bindhosts, ZN-hostsredirect, or Magisk's
# Systemless Hosts already serve one, so write into theirs. Otherwise bind our
# own copy over the system file.
target=
if enabled "$BH"; then
    mode=$(sed -n 's/^operating_mode=//p' "$BH/mode.sh" 2>/dev/null)
    case "$mode" in
        3) target=/data/adb/hosts ;;
        4) target=/data/adb/hostsredirect/hosts ;;
        7|8) target=/system/etc/hosts ;;
        *) target=$BH/system/etc/hosts ;;
    esac
elif enabled /data/adb/modules/hostsredirect && { enabled /data/adb/modules/zygisksu || [ -d /data/adb/hostsredirect ]; }; then
    target=/data/adb/hostsredirect/hosts
elif enabled /data/adb/modules/hosts && [ -f /data/adb/modules/hosts/system/etc/hosts ]; then
    target=/data/adb/modules/hosts/system/etc/hosts
else
    [ -s "$TS/hosts" ] || cat /system/etc/hosts > "$TS/hosts"
    chmod 644 "$TS/hosts"
    chcon u:object_r:system_file:s0 "$TS/hosts"
    if [ "$(cat "$TS/hosts_target" 2>/dev/null)" = "$TS/hosts" ] && grep -q ' /system/etc/hosts ' /proc/self/mountinfo; then
        target=$TS/hosts
    elif mount --bind "$TS/hosts" /system/etc/hosts; then
        target=$TS/hosts
    fi
fi
printf '%s\n' "$target" > "$TS/hosts_target"
[ -f "$MODDIR/disable" ] || sh "$MODDIR/ctl.sh" start
