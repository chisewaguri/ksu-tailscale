# Changelog

## v1.2.0

- Merge Overview and Devices into one WebUI screen, with clearer labels and error messages.
- Add a MagicDNS toggle in Settings.
- Fix Tailscale freezing in the background after starting it from the WebUI.
- Restart Tailscale automatically if it crashes, and cap its log file at 4 MiB.
- Fix hosts sync waking up every second and slowing down shutdown.
- Update Tailscale to 1.106.8.

## v1.1.0

- Fix websites stalling for up to a minute after turning on an exit node.
- Fix exit nodes on mobile data where some traffic bypassed the exit node.
- Route hotspot and USB tethering traffic through the exit node (pauses hardware tethering offload while an exit node is on, which can lower hotspot speed, and restores it when turned off).
- Restore Tailscale routing and firewall rules when Android resets them.
- Update Tailscale to 1.106.4.

## v1.0.0

First release, running Tailscale 1.104.7.

- Run `tailscaled` on `/dev/net/tun` without taking Android's VPN slot, with routing patched for Android's per-network route tables.
- Support KernelSU (with hot install), APatch, and Magisk (`action.sh` WebUI launcher and `/system/bin/tailscale` CLI).
- Resolve MagicDNS device names alongside Private DNS via bindhosts, ZN-hostsredirect, Magisk Systemless Hosts, or a bind mount on `/system/etc/hosts`.
- Show live connection status, IP, active features, and hosts mode in `module.prop`.
- Name the device after the phone instead of `localhost`.
- Support using an exit node or advertising the phone as one.
- Save incoming Taildrop files to `Download/Taildrop`.
- Serve Tailscale SSH for `root` and `shell` in a private `/dev/pts` (reuses `ksu-ssh` keys and tools when installed).
- Add an opt-in timed wakelock to keep the phone awake while connected.
- Add a WebUI to toggle the connection, sign in, pick an exit node, browse peers and copy addresses, toggle settings, and view daemon logs.
