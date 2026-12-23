# Contributing

## Build the module

```sh
sh build.sh
```

This runs the tests and writes `ksu-tailscale-<version>.zip` in the repo root.

You need pnpm and Node.js 22.18+ or 24+ (not 23), plus Git, Bash, curl, and Python 3 as `python`. Go is downloaded for you.

## Where things live

- [build.sh](build.sh) pins the Tailscale checkout, applies the patch, builds the Go overlay, runs tests, and packages the ZIP.
- [android/](android/) holds the Android-specific Go files and [android/tailscale.patch](android/tailscale.patch).
- [module/](module/) holds the scripts that run on the phone:
  - [module/ctl.sh](module/ctl.sh) starts, stops, supervises, and configures `tailscaled`.
  - [module/service.sh](module/service.sh) picks the hosts file target at boot and starts the daemon.
  - [module/customize.sh](module/customize.sh) handles installation on KernelSU, APatch, and Magisk.
  - [module/uninstall.sh](module/uninstall.sh) stops the daemon and cleans up on removal.
- [webui/](webui/) holds the React and `@material/web` interface. `pnpm --dir webui build` writes the output into `module/webroot/`, which is gitignored.

## WebUI and tests

Install the WebUI dependencies, then run the unit tests or dev server:

```sh
pnpm --dir webui install --frozen-lockfile
pnpm --dir webui test
pnpm --dir webui dev
```

Open `/tests/ui.html` on the dev server to run browser checks against a mocked root-manager bridge. Those checks cover the WebUI only, not device networking or the manager WebView.

Go tests run as part of `sh build.sh`. Once `build/source` and `build/overlay.json` exist, you can run one package's tests directly:

```sh
(cd build/source && ./tool/go test -overlay=../overlay.json -count=1 -run '^TestAndroid' ./ipn/ipnlocal)
```

## Watch out for

- Put edits to existing Tailscale files in [android/tailscale.patch](android/tailscale.patch). Put new Go files in [android/](android/) and add them to the `overlay` list in [build.sh](build.sh) so the build includes them.
- `build/source` holds the Tailscale checkout. `build.sh` stops if `build/source` is on a different revision than the pinned one, or has changes that do not match [android/tailscale.patch](android/tailscale.patch).
- Scripts in [module/](module/) run on Android under POSIX `sh` or BusyBox `ash`, not Bash. Keep them free of Bash-only syntax.
- On the phone, runtime state, binaries, the socket, and logs live in `/data/adb/tailscale`. Uninstalling deletes `/data/adb/tailscale/bin` and the hosts entries, but keeps state so reinstalling preserves the device identity. Delete `/data/adb/tailscale` yourself if you need a fresh install while testing.
