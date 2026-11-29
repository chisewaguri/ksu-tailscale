#!/system/bin/sh
# shellcheck disable=SC2034
SKIPUNZIP=1
TS=/data/adb/tailscale

[ "$BOOTMODE" = true ] || abort "Install from KernelSU, APatch, or Magisk Manager"
if [ "$KSU" = true ]; then
    BINDIR=/data/adb/ksu/bin
elif [ "$APATCH" = true ]; then
    BINDIR=/data/adb/ap/bin
elif [ -n "$MAGISK_VER_CODE" ]; then
    BINDIR=
else
    abort "This module requires KernelSU, APatch, or Magisk"
fi
case "$ARCH" in
    arm|arm64|x86|x64) ;;
    x86_64) ARCH=x64 ;;
    *) abort "Unsupported architecture: $ARCH" ;;
esac
[ ! -d /data/adb/modules/magisk-tailscaled ] || abort "Remove magisk-tailscaled before installing this module"

unzip -o "$ZIPFILE" module.prop service.sh hotinstall.sh uninstall.sh ctl.sh tailscale 'webroot/*' -d "$MODPATH" >&2 || abort "Could not extract module"
unzip -jo "$ZIPFILE" "bin/$ARCH/tailscaled" -d "$TMPDIR" >&2 || abort "Could not extract daemon"
mkdir -p "$TS/bin" || abort "Could not create directories"
chmod 700 "$TS" "$TS/bin"
# Replacing the inode allows upgrades while the old daemon is running.
mv -f "$TMPDIR/tailscaled" "$TS/bin/tailscaled" || abort "Could not install daemon"
cp "$MODPATH/tailscale" "$TS/bin/tailscale" || abort "Could not install CLI"
chmod 755 "$TS/bin/tailscaled" "$TS/bin/tailscale" "$MODPATH/ctl.sh" "$MODPATH/service.sh" "$MODPATH/hotinstall.sh" "$MODPATH/uninstall.sh"
if [ -n "$BINDIR" ]; then
    # KernelSU and APatch add this directory to PATH for root shells. Link only
    # the CLI, so a bare tailscaled cannot start a second daemon on default state.
    mkdir -p "$BINDIR" || abort "Could not create bin directory"
    ln -sf "$TS/bin/tailscale" "$BINDIR/tailscale" || abort "Could not link tailscale"
    touch "$MODPATH/skip_mount"
else
    # Magisk does not add its own bin directory to PATH and has no built-in WebUI
    # viewer, so mount the CLI wrapper into /system/bin and keep action.sh.
    unzip -o "$ZIPFILE" action.sh -d "$MODPATH" >&2 || abort "Could not extract action.sh"
    mkdir -p "$MODPATH/system/bin" || abort "Could not create system/bin directory"
    cp "$MODPATH/tailscale" "$MODPATH/system/bin/tailscale" || abort "Could not install CLI wrapper"
    chmod 755 "$MODPATH/action.sh" "$MODPATH/system/bin/tailscale"
fi
export MODULE_HOT_INSTALL_REQUEST=true
export MODULE_HOT_RUN_SCRIPT=hotinstall.sh
if [ "$KSU_HAS_HOT_INSTALL" = true ]; then
    ui_print "- Open the WebUI to connect"
elif [ -z "$BINDIR" ]; then
    ui_print "- Reboot, then tap Action to open the WebUI"
else
    ui_print "- Open the WebUI after reboot to connect"
fi
