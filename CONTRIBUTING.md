# Contributing to KernelSU Tailscale

## Building from source

Building requires a POSIX shell, Git, Go, pnpm, Python 3, and Node.js `^22.18.0` or `>=24.0.0`.

```sh
sh build.sh
```

The script fetches Tailscale 1.106.4 at a pinned revision into `build/source` and applies [android/tailscale.patch](android/tailscale.patch). The patch adds routing for Android's per-network route tables, userspace netstack handling for exit-node traffic and DNS on Android, direct Taildrop saves to `Download/Taildrop`, Android Tailscale SSH (`root` and `shell`), and the hosts file sync. The Android-specific code in [android/](android/) joins the build through a Go overlay, so the checkout stays clean. The script runs the Go and WebUI tests, builds stripped arm, arm64, x86, and x86_64 binaries without the system tray or the upstream web client, then writes `ksu-tailscale-<version>.zip`.

## Releases and nightly builds

- Pushing a `v*` tag builds the ZIP and opens a draft release.
- Every push to `main` replaces the `nightly` pre-release.

## WebUI

The WebUI is React with `@material/web` in [webui/](webui/), built into `module/webroot`. It takes its colors from the root manager theme.

```sh
pnpm --dir webui install --frozen-lockfile
pnpm --dir webui test
pnpm --dir webui dev
```

Open `/tests/ui.html` on the development server to run browser checks against a mocked root-manager bridge. These checks cover the WebUI only, not device networking or the manager WebView.

## Service controls

The WebUI and CLI share one daemon over `/data/adb/tailscale/tailscaled.sock`. [module/ctl.sh](module/ctl.sh) runs under BusyBox `sh`, because Android's `sh` closes the lock descriptor before `flock` can use it. It starts `tailscaled` in init's mount namespace for storage, with a private `/dev/pts`. It sets `TS_ANDROID_PRIVATE_DEVPTS=1` only after that mount succeeds, and Tailscale SSH refuses terminals without it.

```sh
sh /data/adb/modules/ksu-tailscale/ctl.sh status|prefs|connect|disconnect|start|stop|log
sh /data/adb/modules/ksu-tailscale/ctl.sh rename NAME
sh /data/adb/modules/ksu-tailscale/ctl.sh exit-node [NODE]
sh /data/adb/modules/ksu-tailscale/ctl.sh advertise-exit-node|exit-node-allow-lan-access|accept-routes|shields-up|ssh|keep-awake [on|off]
```

Connecting changes only the running and DNS preferences, so settings changed through the CLI stay as they are. On first connect, the device is named after the phone, because Android reports `localhost`.

State, binaries, the socket, and logs live in `/data/adb/tailscale`. Uninstall keeps the state directory, so a reinstall reuses the device identity.

## Hosts file sync

`service.sh` writes the chosen hosts file path to `/data/adb/tailscale/hosts_target`. `tailscaled` keeps a block between `# ksu-tailscale begin` and `# ksu-tailscale end` in that file. It watches the file with inotify and restores the block after another program rewrites it. It waits while bindhosts holds `/dev/bindhosts_lockfile`. Names already in the file take precedence over tailnet names.
