# KernelSU Tailscale

Runs Tailscale as a root daemon on Android without using Android's VPN slot. MagicDNS device names work with Private DNS on, along with exit nodes, Tailscale SSH, and Taildrop.

[![Release](https://img.shields.io/github/v/release/chisewaguri/ksu-tailscale?logo=github&label=Release)](https://github.com/chisewaguri/ksu-tailscale/releases/latest)
[![Downloads](https://img.shields.io/github/downloads/chisewaguri/ksu-tailscale/total?logo=github&label=Downloads)](https://github.com/chisewaguri/ksu-tailscale/releases)

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="assets/webui-dark.png">
  <img alt="KernelSU Tailscale WebUI" src="assets/webui-light.png" width="900">
</picture>

> [!NOTE]
> MagicDNS writes tailnet device names (`nas`, `nas.tailnet.ts.net`) to `/etc/hosts` so Android Private DNS keeps working. If [bindhosts](https://github.com/bindhosts/bindhosts), [ZN-hostsredirect](https://github.com/aviraxp/ZN-hostsredirect), or Magisk Systemless Hosts is enabled, it writes into their hosts file instead of replacing it. Split DNS and search domains are not supported.

## Requirements

- [KernelSU](https://github.com/tiann/KernelSU), [APatch](https://github.com/bmax121/APatch), or [Magisk](https://github.com/topjohnwu/Magisk)
- An `arm`, `arm64`, `x86`, or `x86_64` device with kernel TUN support

## Usage

1. Flash the ZIP from [Releases](https://github.com/chisewaguri/ksu-tailscale/releases/latest). Reboot unless your KernelSU build supports hot install.
2. Open the WebUI from the module page on KernelSU and APatch, or tap **Action** on Magisk to open [KsuWebUIStandalone](https://github.com/KOWX712/KsuWebUIStandalone) or [WebUI X](https://github.com/MMRLApp/WebUI-X-Portable) (opens the KsuWebUIStandalone download page if neither is installed).
3. Turn on the switch at the top and sign in through your browser.

Incoming Taildrop files save to `Download/Taildrop`. Root shells also get the `tailscale` command.

## Credits

- [Tailscale](https://github.com/tailscale/tailscale) for `tailscaled` and the CLI, licensed BSD-3-Clause.
- [kernelsu-alt](https://github.com/KOWX712/kernelsu-alt) for the WebUI bridge, licensed Apache-2.0.
- [bindhosts](https://github.com/bindhosts/bindhosts) for hosts-file integration.
- [System App Nuker](https://github.com/chisewaguri/systemapp_nuker) and [Tricky Addon](https://github.com/KOWX712/Tricky-Addon-Update-Target-List) for the WebUI and Magisk action launcher.

Build instructions are in [CONTRIBUTING.md](CONTRIBUTING.md).

## Links

[![Download](https://custom-icon-badges.demolab.com/badge/-Download-F25278?style=for-the-badge&logo=download&logoColor=white)](https://github.com/chisewaguri/ksu-tailscale/releases/latest)
[![Issue](https://custom-icon-badges.demolab.com/badge/-Open%20Issue-palegreen?style=for-the-badge&logo=github&logoColor=black)](https://github.com/chisewaguri/ksu-tailscale/issues)
[![Changelog](https://custom-icon-badges.demolab.com/badge/-Changelog-orange?style=for-the-badge&logo=history&logoColor=white)](CHANGELOG.md)

Licensed under [GPL-3.0](LICENSE).
