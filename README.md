# KernelSU Tailscale

Tailscale for rooted Android, as a KernelSU, APatch, or Magisk module. It leaves Android's VPN slot free for other apps.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="assets/webui-dark.png">
  <img alt="KernelSU Tailscale WebUI" src="assets/webui-light.png" width="900">
</picture>

## Install

1. Flash the ZIP from [Releases](https://github.com/chisewaguri/ksu-tailscale/releases/latest) and reboot (unless your KernelSU supports hot install).
2. Open the WebUI in KernelSU or APatch, or tap Action on Magisk (needs [KsuWebUIStandalone](https://github.com/KOWX712/KsuWebUIStandalone) or [WebUI X](https://github.com/MMRLApp/WebUI-X-Portable)).
3. Turn it on and sign in.

MagicDNS names like `macbook` work even with Private DNS on, because they're written to the hosts file. Split DNS and search domains aren't supported.

Taildrop files go to `Download/Taildrop`.

See [CHANGELOG.md](CHANGELOG.md) for release notes and [CONTRIBUTING.md](CONTRIBUTING.md) to build from source.

## Credits

- [Tailscale](https://github.com/tailscale/tailscale) for `tailscaled` and the CLI, licensed BSD-3-Clause.
- [kernelsu-alt](https://github.com/KOWX712/kernelsu-alt) for the WebUI bridge, licensed Apache-2.0.
- [bindhosts](https://github.com/bindhosts/bindhosts) for hosts-file integration.
- [System App Nuker](https://github.com/chisewaguri/systemapp_nuker) and [Tricky Addon](https://github.com/KOWX712/Tricky-Addon-Update-Target-List) for the WebUI and Magisk action launcher.

Licensed under [GPL-3.0](LICENSE).
