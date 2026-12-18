#!/bin/sh
set -eu
cd "$(dirname "$0")"
VERSION=1.106.4
# The module version comes from module.prop, so the ZIP name cannot drift from it.
MODULE_VERSION=$(sed -n 's/^version=v//p' module/module.prop)
[ -n "$MODULE_VERSION" ] || { printf 'module.prop has no version\n' >&2; exit 1; }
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
# The overlay adds the Android hosts sync, Taildrop, SSH, and routing files without copying them into the checkout.
dst="$SOURCE/ipn/ipnlocal"
dns_dst="$SOURCE/net/dns/resolver"
td_dst="$SOURCE/feature/taildrop"
user_dst="$SOURCE/util/osuser"
ssh_dst="$SOURCE/ssh/tailssh"
fw_dst="$SOURCE/util/linuxfw"
router_dst="$SOURCE/wgengine/router/osrouter"
printf '{"Replace":{"%s/peerhosts.go":"%s/android/peerhosts.go","%s/peerhosts_stub.go":"%s/android/peerhosts_stub.go","%s/peerhosts_test.go":"%s/android/peerhosts_test.go","%s/android_wakelock.go":"%s/android/wakelock.go","%s/android_wakelock_test.go":"%s/android/wakelock_test.go","%s/android_tether_routes.go":"%s/android/tether_routes.go","%s/android_tether_routes_test.go":"%s/android/tether_routes_test.go","%s/android_exitnode_test.go":"%s/android/exitnode_dns_test.go","%s/android_taildrop.go":"%s/android/taildrop.go","%s/android_taildrop_test.go":"%s/android/taildrop_test.go","%s/android_osuser.go":"%s/android/ssh_osuser.go","%s/android_osuser_test.go":"%s/android/ssh_osuser_test.go","%s/android_tailssh.go":"%s/android/ssh_tailssh.go","%s/android_tailssh_test.go":"%s/android/ssh_tailssh_test.go","%s/android_linuxfw.go":"%s/android/linuxfw_android.go","%s/android_linuxfw_test.go":"%s/android/linuxfw_android_test.go","%s/android_router_test.go":"%s/android/router_android_test.go","%s/android_tether_offload.go":"%s/android/tether_offload.go","%s/android_tether_offload_test.go":"%s/android/tether_offload_test.go"}}\n' \
    "$dst" "$PWD" "$dst" "$PWD" "$dst" "$PWD" "$dst" "$PWD" "$dst" "$PWD" "$dst" "$PWD" "$dst" "$PWD" "$dns_dst" "$PWD" "$td_dst" "$PWD" "$td_dst" "$PWD" "$user_dst" "$PWD" "$user_dst" "$PWD" "$ssh_dst" "$PWD" "$ssh_dst" "$PWD" "$fw_dst" "$PWD" "$fw_dst" "$PWD" "$router_dst" "$PWD" "$router_dst" "$PWD" "$router_dst" "$PWD" > build/overlay.json
if [ "${SKIP_TESTS:-0}" != 1 ]; then
    (cd "$SOURCE" && ./tool/go test -overlay=../overlay.json -count=1 -run '^TestAndroid(Hosts|Wakelock|Tether)' ./ipn/ipnlocal)
    (cd "$SOURCE" && ./tool/go test -overlay=../overlay.json -count=1 -run '^TestAndroidExitNode' ./net/dns/resolver)
    (cd "$SOURCE" && ./tool/go test -overlay=../overlay.json -count=1 -run '^TestAndroidTaildrop' ./feature/taildrop)
    (cd "$SOURCE" && ./tool/go test -overlay=../overlay.json -count=1 -run '^TestAndroidSSH' ./util/osuser)
    (cd "$SOURCE" && ./tool/go test -overlay=../overlay.json -count=1 -run '^TestAndroidTailssh' ./ssh/tailssh)
    (cd "$SOURCE" && ./tool/go test -overlay=../overlay.json -count=1 -run '^(TestAddAndDelConnmarkSaveRule|TestAndroid)' ./util/linuxfw)
    (cd "$SOURCE" && ./tool/go test -overlay=../overlay.json -count=1 -run '^TestAndroid' ./wgengine/router/osrouter)
fi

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
[ "${SKIP_TESTS:-0}" = 1 ] || pnpm --dir webui test
pnpm --dir webui build
ZIP_NAME="ksu-tailscale-$MODULE_VERSION.zip" python3 -I - <<'PY'
import os
from pathlib import Path
from zipfile import ZipFile, ZIP_DEFLATED

root = Path.cwd()
with ZipFile(root / os.environ['ZIP_NAME'], 'w', ZIP_DEFLATED) as archive:
    for directory in (root / 'module', root / 'build/bin'):
        for path in sorted(directory.rglob('*')):
            if path.is_file():
                base = directory.parent if directory.name == 'bin' else directory
                archive.write(path, path.relative_to(base))
    archive.write(root / 'LICENSE', 'LICENSE')
    archive.write(root / 'build/source/LICENSE', 'LICENSE.tailscale')
PY
