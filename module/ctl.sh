#!/system/bin/sh
TS=/data/adb/tailscale
PIDFILE=$TS/tailscaled.pid
# tailscaled holds a timed kernel wakelock while this file exists and it is connected.
KEEP_AWAKE=$TS/keep_awake
export HOME=$TS
export TS_LOGS_DIR=$TS
export PATH="/data/adb/ksu/bin:/data/adb/ap/bin:/data/adb/magisk:/system/bin:$PATH"
umask 077

fail() { printf '%s\n' "$*" >&2; exit 1; }
running() {
    [ -f "$PIDFILE" ] || return 1
    read -r pid < "$PIDFILE"
    case "$pid" in ''|*[!0-9]*) return 1 ;; esac
    [ "$pid" -gt 1 ] || return 1
    case "$(readlink "/proc/$pid/exe" 2>/dev/null)" in
        "$TS/bin/tailscaled"|"$TS/bin/tailscaled (deleted)") kill -0 "$pid" 2>/dev/null ;;
        *) return 1 ;;
    esac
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
    start|stop|connect|disconnect|rename|exit-node|advertise-exit-node|ssh|exit-node-allow-lan-access|accept-routes|accept-dns|shields-up) ;;
    *) fail "Usage: $0 start|stop|status|prefs|connect|disconnect|log|rename NAME|exit-node NODE|keep-awake [on|off]|advertise-exit-node|exit-node-allow-lan-access|accept-routes|accept-dns|shields-up|ssh on|off" ;;
esac

BB=$(command -v busybox 2>/dev/null || true)
# Android's sh closes descriptors opened by exec in child processes, so
# BusyBox flock could not see the lock below. BusyBox ash keeps them open.
if [ -z "$TS_CTL_ASH" ] && [ -x "$BB" ]; then
    export TS_CTL_ASH=1
    exec "$BB" sh "$0" "$@"
fi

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

# Restarts tailscaled when it dies, until stop removes the PID file or another
# start replaces it. The first delay must outlast stop's one-second poll.
supervise() {
    trap '' HUP
    # Android freezes and kills an app's whole cgroup, and the WebUI starts this in the root manager's.
    for cg in /sys/fs/cgroup /dev/cg2_bpf /acct /dev/memcg/apps /dev/cpuset /dev/cpuctl; do
        [ ! -w "$cg/cgroup.procs" ] || echo 0 > "$cg/cgroup.procs"
    done 2>/dev/null
    # Redirecting the call instead would leave copies of the lock and the caller's output open.
    exec </dev/null >/dev/null 2>&1 9>&-
    delay=5
    while :; do
        started=$(date +%s 2>/dev/null || echo 0)
        # tailscaled truncates this log when it grows, so it has to be opened for append.
        launch_daemon "$TS/bin/tailscaled" --statedir="$TS" --socket="$TS/tailscaled.sock" --tun=tailscale0 >>"$TS/tailscaled.log" 2>&1 &
        pid=$!
        printf '%s\n' "$pid" > "$PIDFILE" || { kill "$pid"; return; }
        wait "$pid"
        code=$?
        now=$(date +%s 2>/dev/null || echo 0)
        [ "$started" -le 0 ] || [ $((now - started)) -lt 60 ] || delay=5
        sleep "$delay"
        [ "$(cat "$PIDFILE" 2>/dev/null)" = "$pid" ] || return
        printf 'tailscaled exited with code %s, restarting\n' "$code" >> "$TS/tailscaled.log"
        delay=$((delay * 2))
        [ "$delay" -le 300 ] || delay=300
    done
}

start() {
    running && return 0
    if [ ! -e /dev/net/tun ] && [ -c /dev/tun ]; then
        mkdir -p /dev/net || fail "Could not create the TUN directory"
        ln -s /dev/tun /dev/net/tun || fail "Could not expose the TUN device"
    fi
    [ -c /dev/net/tun ] || fail "Kernel TUN device is unavailable"
    rm -f "$PIDFILE"
    : > "$TS/tailscaled.log"
    supervise &
    for _ in 1 2 3 4 5 6 7 8 9 10; do
        sleep 1
        running || { rm -f "$PIDFILE"; tail -n 30 "$TS/tailscaled.log" >&2; return 1; }
        "$TS/bin/tailscale" status --json --peers=false >/dev/null 2>&1 && return 0
    done
    fail "Tailscale did not start. See Settings > Log."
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

clear_hosts() {
    target=$(cat "$TS/hosts_target" 2>/dev/null) || return 0
    [ -f "$target" ] || return 0
    grep -q '^# ksu-tailscale begin$' "$target" 2>/dev/null || return 0
    tmp="$TS/hosts.cleanup.$$"
    sed '/^# ksu-tailscale begin$/,/^# ksu-tailscale end$/d' "$target" > "$tmp" 2>/dev/null || {
        rm -f "$tmp"
        return 0
    }
    # write through the target so a bind mount keeps the same inode.
    cat "$tmp" > "$target" 2>/dev/null || true
    rm -f "$tmp"
}

stop() {
    if running; then
        kill "$pid" 2>/dev/null || { running && return 1; }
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
    rm -f "$PIDFILE" "$TS/tailscaled.sock"
    # tailscaled restores this on a clean exit. This catches a daemon that was killed.
    if [ -f "$TS/tether_offload_prev" ]; then
        prev=$(cat "$TS/tether_offload_prev")
        case "$prev" in
            ''|null) settings delete global tether_offload_disabled >/dev/null 2>&1 ;;
            *) settings put global tether_offload_disabled "$prev" >/dev/null 2>&1 ;;
        esac && rm -f "$TS/tether_offload_prev"
    fi
    # a killed daemon cannot run its hosts-sync shutdown cleanup.
    clear_hosts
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
    running || fail "Turn Tailscale on first."
    "$TS/bin/tailscale" set "--$flag=$val"
}

mkdir -p "$TS" || fail "Could not create state directory"
chmod 700 "$TS"
exec 9>"$TS/control.lock" || fail "Could not open service lock"
[ -x "$BB" ] || fail "Root manager BusyBox is unavailable"
"$BB" flock -n 9 || fail "Another change is still running. Try again shortly."
case "$1" in
    start) start && ensure_hostname ;;
    stop) stop ;;
    connect)
        start || exit 1
        ensure_hostname
        # Edit only this preference so reconnecting keeps the user's settings.
        "$TS/bin/tailscale" debug localapi PATCH /localapi/v0/prefs \
            '{"WantRunning":true,"WantRunningSet":true}' >/dev/null || exit 1
        state=$("$TS/bin/tailscale" status --json --peers=false) || exit 1
        if printf '%s\n' "$state" | grep -q '"BackendState"[[:space:]]*:[[:space:]]*"NeedsLogin"'; then
            "$TS/bin/tailscale" debug localapi POST /localapi/v0/login-interactive >/dev/null || exit 1
            for _ in 1 2 3 4 5 6 7 8 9 10; do
                state=$("$TS/bin/tailscale" status --json --peers=false) || exit 1
                printf '%s\n' "$state" | grep -q '"AuthURL"[[:space:]]*:[[:space:]]*"https://' && exit 0
                sleep 1
            done
            fail "The sign-in page is not ready. Tap Sign in again."
        fi
        ;;
    disconnect)
        running || exit 0
        "$TS/bin/tailscale" down ;;
    rename)
        [ -n "$2" ] || fail "Enter a device name"
        running || fail "Turn Tailscale on first."
        "$TS/bin/tailscale" set --hostname="$2" ;;
    advertise-exit-node|ssh|exit-node-allow-lan-access|accept-routes|accept-dns|shields-up)
        [ $# -eq 2 ] || fail "Usage: $0 $1 [on|off]"
        set_bool "$1" "$2" ;;
    exit-node)
        [ $# -eq 2 ] || fail "Usage: $0 exit-node NODE"
        running || fail "Turn Tailscale on first."
        "$TS/bin/tailscale" set --exit-node="$2" ;;
    keep-awake)
        [ $# -eq 2 ] || fail "Usage: $0 keep-awake [on|off]"
        case "$2" in
            on)
                [ -w /sys/power/wake_lock ] || fail "This device does not support Keep awake."
                : > "$KEEP_AWAKE" || fail "Could not save keep-awake setting"
                ;;
            off) rm -f "$KEEP_AWAKE" ;;
            *) fail "Usage: $0 keep-awake [on|off]" ;;
        esac ;;
esac
