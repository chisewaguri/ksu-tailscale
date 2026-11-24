#!/system/bin/sh
MODDIR=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
sh "$MODDIR/ctl.sh" stop || exit 1
exec sh "$MODDIR/service.sh"
