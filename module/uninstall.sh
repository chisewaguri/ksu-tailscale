#!/system/bin/sh
MODDIR=${0%/*}
sh "$MODDIR/ctl.sh" stop || exit 1
# Stopping the daemon removes its names. This catches a daemon that crashed.
target=$(cat /data/adb/tailscale/hosts_target 2>/dev/null)
[ ! -f "$target" ] || sed -i '/^# ksu-tailscale begin$/,/^# ksu-tailscale end$/d' "$target"
rm -f /data/adb/tailscale/hosts_target
for dir in /data/adb/ksu/bin /data/adb/ap/bin; do
    [ "$(readlink "$dir/tailscale" 2>/dev/null)" != "/data/adb/tailscale/bin/tailscale" ] || rm -f "$dir/tailscale"
done
# Keep the device identity so reinstalling does not require enrolling again.
rm -rf /data/adb/tailscale/bin
