#!/system/bin/sh
TS=/data/adb/tailscale
PIDFILE=$TS/tailscaled.pid
KEEP_AWAKE=$TS/keep_awake
WAKELOCK=ksu_tailscale
# 90-second timed kernel wakelock. tailscaled refreshes it while running so a crash cannot leak it.
WAKELOCK_NS=90000000000
WAKE_LOCK_FILE=${TS_WAKE_LOCK_FILE:-/sys/power/wake_lock}
WAKE_UNLOCK_FILE=${TS_WAKE_UNLOCK_FILE:-/sys/power/wake_unlock}
export HOME=$TS
export TS_LOGS_DIR=$TS
export PATH="/data/adb/ksu/bin:/data/adb/ap/bin:/data/adb/magisk:/system/bin:$PATH"
umask 077
BB=$(command -v busybox 2>/dev/null || true)
# Android's sh closes descriptors opened by exec in child processes, so
# BusyBox flock could not see the lock below. BusyBox ash keeps them open.
if [ -z "$TS_CTL_ASH" ] && [ -x "$BB" ]; then
    export TS_CTL_ASH=1
    exec "$BB" sh "$0" "$@"
fi

fail() { printf '%s\n' "$*" >&2; exit 1; }
wakelock_acquire() {
    [ -w "$WAKE_LOCK_FILE" ] && printf '%s %s\n' "$WAKELOCK" "$WAKELOCK_NS" > "$WAKE_LOCK_FILE" 2>/dev/null
}
wakelock_release() {
    [ -w "$WAKE_UNLOCK_FILE" ] && printf '%s\n' "$WAKELOCK" > "$WAKE_UNLOCK_FILE" 2>/dev/null || true
}
running() {
    [ -f "$PIDFILE" ] || return 1
    read -r pid < "$PIDFILE"
    case "$pid" in ''|*[!0-9]*) return 1 ;; esac
    [ "$pid" -gt 1 ] || return 1
    case "$(readlink "/proc/$pid/exe")" in
        "$TS/bin/tailscaled"|"$TS/bin/tailscaled (deleted)") kill -0 "$pid" 2>/dev/null ;;
        *) return 1 ;;
    esac
}

# Boot services cannot see /storage/emulated/0, so join init's mount namespace
# for Taildrop. Apps can list the shared /dev/pts and spot a root SSH terminal,
# so tailscaled only opens terminals when TS_ANDROID_PRIVATE_DEVPTS=1. If the
# private mount fails, tailscaled still starts, so the connection stays up.
launch_daemon() {
    trap '' HUP
    [ -x "$BB" ] || exec "$@"
    # A slave copy keeps storage that MediaProvider remounts after boot. BusyBox
    # unshare defaults to private, which would keep the dead mount.
    if "$BB" unshare -m --propagation slave -- true 2>/dev/null; then
        # shellcheck disable=SC2016
        set -- "$BB" unshare -m --propagation slave -- "$BB" sh -c '
            "$0" mount -t devpts -o nosuid,noexec,newinstance,ptmxmode=0666,mode=0620,gid=2000 devpts /dev/pts 2>/dev/null &&
                export TS_ANDROID_PRIVATE_DEVPTS=1
            exec "$@"' "$BB" "$@"
    fi
    # Wrapped last so it runs first, and unshare copies init's namespace.
    "$BB" nsenter -t 1 -m -- true 2>/dev/null && set -- "$BB" nsenter -t 1 -m -- "$@"
    exec "$@"
}

start() {
    running && return 0
    if [ ! -e /dev/net/tun ] && [ -c /dev/tun ]; then
        mkdir -p /dev/net || fail "Could not create the TUN directory"
        ln -s /dev/tun /dev/net/tun || fail "Could not expose the TUN device"
    fi
    [ -c /dev/net/tun ] || fail "Kernel TUN device is unavailable"
    launch_daemon "$TS/bin/tailscaled" --statedir="$TS" --socket="$TS/tailscaled.sock" --tun=tailscale0 </dev/null >"$TS/tailscaled.log" 2>&1 9>&- &
    pid=$!
    printf '%s\n' "$pid" > "$PIDFILE" || { kill "$pid"; fail "Could not record daemon PID"; }
    for _ in 1 2 3 4 5 6 7 8 9 10; do
        sleep 1
        running || { tail -n 30 "$TS/tailscaled.log" >&2; return 1; }
        if "$TS/bin/tailscale" status --json >/dev/null 2>&1; then
            [ ! -f "$KEEP_AWAKE" ] || wakelock_acquire || true
            return 0
        fi
    done
    fail "Daemon did not become ready. Check its log."
}

# Android reports its hostname as localhost, so name the device after the
# phone unless the user chose a name.
ensure_hostname() {
    [ -z "$("$TS/bin/tailscale" get hostname 2>/dev/null)" ] || return 0
    name=$(settings get global device_name 2>/dev/null)
    case "$name" in ''|null) name=$(getprop ro.product.marketname) ;; esac
    [ -n "$name" ] || name=$(getprop ro.product.model)
    [ -z "$name" ] || "$TS/bin/tailscale" set --hostname="$name" >/dev/null 2>&1 || true
}

stop() {
    if running; then
        kill "$pid" || return 1
        for _ in 1 2 3 4 5 6 7 8 9 10; do
            running || break
            sleep 1
        done
        if running; then
            kill -9 "$pid" 2>/dev/null || true
            for _ in 1 2 3 4 5; do
                running || break
                sleep 1
            done
        fi
        running && fail "Daemon is still stopping. Its PID file has been kept."
    fi
    wakelock_release
    # tailscaled restores this on a clean exit. This catches a daemon that was killed.
    if [ -f "$TS/tether_offload_prev" ]; then
        prev=$(cat "$TS/tether_offload_prev")
        case "$prev" in
            ''|null) settings delete global tether_offload_disabled >/dev/null 2>&1 ;;
            *) settings put global tether_offload_disabled "$prev" >/dev/null 2>&1 ;;
        esac && rm -f "$TS/tether_offload_prev"
    fi
    rm -f "$PIDFILE" "$TS/tailscaled.sock"
    prop=/data/adb/modules/ksu-tailscale/module.prop
    [ ! -f "$prop" ] || sed -i 's/^description=.*/description=status: stopped/' "$prop" 2>/dev/null || true
}

set_bool() {
    flag=$1; val_arg=$2
    case "$val_arg" in
        on) val=true ;;
        off) val=false ;;
        *) fail "Usage: $0 $flag [on|off]" ;;
    esac
    running || fail "Start the daemon first"
    "$TS/bin/tailscale" set "--$flag=$val"
}

case "$1" in
    status)
        if running; then
            exec "$TS/bin/tailscale" status --json
        fi
        printf '{"BackendState":"DaemonStopped"}\n'
        exit 0
        ;;
    prefs)
        if running; then
            exec "$TS/bin/tailscale" debug localapi GET /localapi/v0/prefs
        fi
        printf '{}\n'
        exit 0
        ;;
    advertise-exit-node|ssh|exit-node-allow-lan-access|accept-routes|shields-up)
        if [ $# -eq 1 ]; then
            if running; then
                exec "$TS/bin/tailscale" get "$1"
            fi
            printf 'false\n'
            exit 0
        fi
        ;;
    exit-node)
        if [ $# -eq 1 ]; then
            if running; then
                exec "$TS/bin/tailscale" get exit-node
            fi
            printf '\n'
            exit 0
        fi
        ;;
    keep-awake)
        if [ $# -eq 1 ]; then
            if [ -f "$KEEP_AWAKE" ]; then
                printf 'true\n'
            else
                printf 'false\n'
            fi
            exit 0
        fi
        ;;
    log) [ ! -f "$TS/tailscaled.log" ] || tail -n 100 "$TS/tailscaled.log"; exit 0 ;;
    start|stop|connect|disconnect|rename) ;;
    *) fail "Usage: $0 start|stop|status|prefs|connect|disconnect|log|rename NAME|exit-node [NODE]|advertise-exit-node|exit-node-allow-lan-access|accept-routes|shields-up|ssh|keep-awake [on|off]" ;;
esac
mkdir -p "$TS" || fail "Could not create state directory"
chmod 700 "$TS"
exec 9>"$TS/control.lock" || fail "Could not open service lock"
[ -x "$BB" ] || fail "Root manager BusyBox is unavailable"
"$BB" flock -n 9 || fail "Another service operation is running"
case "$1" in
    start) start && ensure_hostname ;;
    stop) stop ;;
    connect)
        start || exit 1
        ensure_hostname
        # Edit only these preferences so reconnecting keeps settings changed through the CLI.
        "$TS/bin/tailscale" debug localapi PATCH /localapi/v0/prefs \
            '{"WantRunning":true,"WantRunningSet":true,"CorpDNS":true,"CorpDNSSet":true}' >/dev/null || exit 1
        [ ! -f "$KEEP_AWAKE" ] || wakelock_acquire || true
        state=$("$TS/bin/tailscale" status --json) || exit 1
        if printf '%s\n' "$state" | grep -q '"BackendState"[[:space:]]*:[[:space:]]*"NeedsLogin"'; then
            "$TS/bin/tailscale" debug localapi POST /localapi/v0/login-interactive >/dev/null || exit 1
            for _ in 1 2 3 4 5 6 7 8 9 10; do
                state=$("$TS/bin/tailscale" status --json) || exit 1
                printf '%s\n' "$state" | grep -q '"AuthURL"[[:space:]]*:[[:space:]]*"https://' && exit 0
                sleep 1
            done
            fail "Sign-in URL is not ready. Refresh to check again."
        fi
        ;;
    disconnect)
        "$TS/bin/tailscale" down || exit 1
        wakelock_release ;;
    rename)
        [ -n "$2" ] || fail "Enter a device name"
        running || fail "Start the daemon first"
        "$TS/bin/tailscale" set --hostname="$2" ;;
    advertise-exit-node|ssh|exit-node-allow-lan-access|accept-routes|shields-up)
        [ $# -eq 2 ] || fail "Usage: $0 $1 [on|off]"
        set_bool "$1" "$2" ;;
    exit-node)
        [ $# -eq 2 ] || fail "Usage: $0 exit-node [NODE]"
        running || fail "Start the daemon first"
        "$TS/bin/tailscale" set --exit-node="$2" ;;
    keep-awake)
        [ $# -eq 2 ] || fail "Usage: $0 keep-awake [on|off]"
        case "$2" in
            on)
                [ -w "$WAKE_LOCK_FILE" ] || fail "Kernel wakelock is unavailable"
                wakelock_acquire || fail "Could not acquire kernel wakelock"
                if ! running; then
                    wakelock_release
                fi
                : > "$KEEP_AWAKE" || fail "Could not save keep-awake setting"
                ;;
            off)
                rm -f "$KEEP_AWAKE"
                wakelock_release
                ;;
            *) fail "Usage: $0 keep-awake [on|off]" ;;
        esac ;;
esac
