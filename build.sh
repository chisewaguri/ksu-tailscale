#!/bin/sh
set -eu
cd "$(dirname "$0")"
VERSION=1.106.4
REVISION=495fc46e0376ace00c2c941cafd9d43a7be01e73
SOURCE="$PWD/build/source"
mkdir -p build
if [ ! -d "$SOURCE" ]; then
    git clone --depth 1 --branch "v$VERSION" https://github.com/tailscale/tailscale.git "$SOURCE"
fi
[ "$(git -C "$SOURCE" rev-parse HEAD)" = "$REVISION" ] || { printf 'Unexpected Tailscale revision\n' >&2; exit 1; }
PATCH_FILE="$PWD/android/tailscale.patch"
if [ -z "$(git -C "$SOURCE" status --porcelain)" ]; then
    git -C "$SOURCE" apply --unidiff-zero "$PATCH_FILE"
else
    git -C "$SOURCE" diff --src-prefix=a/ --dst-prefix=b/ --unified=0 --no-color | cmp -s - "$PATCH_FILE" ||
        { printf 'Tailscale source has unexpected local changes\n' >&2; exit 1; }
fi
# The overlay adds the Android files to the checkout without copying them in.
overlay="
ipn/ipnlocal/peerhosts.go=peerhosts.go
ipn/ipnlocal/peerhosts_stub.go=peerhosts_stub.go
ipn/ipnlocal/peerhosts_test.go=peerhosts_test.go
ipn/ipnlocal/android_wakelock.go=wakelock.go
ipn/ipnlocal/android_wakelock_test.go=wakelock_test.go
ipn/ipnlocal/android_logcap.go=logcap.go
ipn/ipnlocal/android_logcap_test.go=logcap_test.go
ipn/ipnlocal/android_tether_routes.go=tether_routes.go
ipn/ipnlocal/android_tether_routes_test.go=tether_routes_test.go
net/dns/resolver/android_exitnode_test.go=exitnode_dns_test.go
feature/taildrop/android_taildrop.go=taildrop.go
feature/taildrop/android_taildrop_test.go=taildrop_test.go
util/osuser/android_osuser.go=ssh_osuser.go
util/osuser/android_osuser_test.go=ssh_osuser_test.go
ssh/tailssh/android_tailssh.go=ssh_tailssh.go
ssh/tailssh/android_tailssh_test.go=ssh_tailssh_test.go
util/linuxfw/android_linuxfw.go=linuxfw_android.go
util/linuxfw/android_linuxfw_test.go=linuxfw_android_test.go
wgengine/router/osrouter/android_router_test.go=router_android_test.go
wgengine/router/osrouter/android_tether_offload.go=tether_offload.go
wgengine/router/osrouter/android_tether_offload_test.go=tether_offload_test.go
"
sep='{"Replace":{'
for entry in $overlay; do
    printf '%s"%s/%s":"%s/android/%s"' "$sep" "$SOURCE" "${entry%%=*}" "$PWD" "${entry#*=}"
    sep=,
done > build/overlay.json
printf '}}\n' >> build/overlay.json
for spec in \
    'ipn/ipnlocal:^TestAndroid(Hosts|Wakelock|LogCap|Tether)' \
    'net/dns/resolver:^TestAndroidExitNode' \
    'feature/taildrop:^TestAndroidTaildrop' \
    'util/osuser:^TestAndroidSSH' \
    'ssh/tailssh:^TestAndroidTailssh' \
    'util/linuxfw:^(TestAddAndDelConnmarkSaveRule|TestAndroid)' \
    'wgengine/router/osrouter:^TestAndroid'; do
    (cd "$SOURCE" && ./tool/go test -overlay=../overlay.json -count=1 -run "${spec#*:}" "./${spec%%:*}")
done

# Linux builds include the kernel router and upstream's Android DNS and CA-root fallbacks.
for spec in arm:arm arm64:arm64 x86:386 x64:amd64; do
    arch=${spec%%:*}
    goarch=${spec#*:}
    mkdir -p "build/bin/$arch"
    (cd "$SOURCE" && TS_USE_TOOLCHAIN=1 CGO_ENABLED=0 GOOS=linux GOARCH="$goarch" GOARM=7 GOFLAGS=-overlay=../overlay.json \
        TAGS=ts_include_cli,ts_omit_systray,ts_omit_webclient \
        sh ./build_dist.sh --strip -o "../bin/$arch/tailscaled" ./cmd/tailscaled)
done
pnpm --dir webui install --frozen-lockfile
pnpm --dir webui test
pnpm --dir webui build
VERSION_NAME=$(sed -n 's/^version=v//p' module/module.prop)
VERSION_NAME="$VERSION_NAME" python -I - <<'PY'
import os
from pathlib import Path
from zipfile import ZipFile, ZIP_DEFLATED

root = Path.cwd()
with ZipFile(root / f"ksu-tailscale-{os.environ['VERSION_NAME']}.zip", 'w', ZIP_DEFLATED) as archive:
    for directory in (root / 'module', root / 'build/bin'):
        for path in sorted(directory.rglob('*')):
            if path.is_file():
                base = directory.parent if directory.name == 'bin' else directory
                archive.write(path, path.relative_to(base))
    archive.write(root / 'LICENSE', 'LICENSE')
    archive.write(root / 'build/source/LICENSE', 'LICENSE.tailscale')
PY
