## KernelSU Tailscale
Native Tailscale daemon for KernelSU, APatch, and Magisk, with MagicDNS alongside Android Private DNS.

### Changelog

### v1.0.0

> First release. Runs Tailscale 1.104.7 with a WebUI, MagicDNS device names, exit nodes, Taildrop, and Tailscale SSH.

#### Module
- run `tailscaled` from `/data/adb/tailscale` on `/dev/net/tun` without using Android's VPN slot, with routing patched for Android's per-network route tables
- support KernelSU (with hot install), APatch, and Magisk (with `action.sh` WebUI launcher and `/system/bin/tailscale` CLI)
- resolve MagicDNS device names with Private DNS on, through `bindhosts`, `ZN-hostsredirect`, Magisk Systemless Hosts, or a bind mount on `/system/etc/hosts`
- update `module.prop` with live connection status, IP, active features, and hosts mode
- name the device after the phone instead of `localhost`
- use an exit node, or share this phone's internet as one
- save incoming Taildrop files to `Download/Taildrop`
- serve Tailscale SSH for `root` and `shell` inside a private `/dev/pts`, reusing `ksu-ssh` keys and tools when installed
- keep the phone awake while connected with an opt-in timed wakelock

#### WebUI
- connect and disconnect from the hero switch, copy IPv4/IPv6 addresses, and pick an exit node on Overview
- show **No contact** when Tailscale cannot reach its servers, and **Sign in** when re-authentication is needed
- list devices by online and offline with last-seen times and copyable names and addresses
- keep all feature switches in Settings behind the gear icon, with an **Enabled settings** summary card on Overview
