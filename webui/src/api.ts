import { exec, isKsuWebui } from 'kernelsu-alt'

const ctl = '/data/adb/modules/ksu-tailscale/ctl.sh'
export const shellQuote = (value: string) => `'${value.replaceAll("'", "'\\''")}'`

export interface Peer {
  HostName: string
  DNSName?: string
  TailscaleIPs?: string[]
  Online?: boolean
  OS?: string
  ExitNode?: boolean
  ExitNodeOption?: boolean
  LastSeen?: string
}

export interface Status {
  BackendState: string
  Version?: string
  AuthURL?: string
  Self?: Peer
  Peer?: Record<string, Peer>
  Health?: string[]
}

export type ControlAction =
  | 'status'
  | 'prefs'
  | 'start'
  | 'stop'
  | 'connect'
  | 'disconnect'
  | 'log'
  | 'rename'
  | 'exit-node'
  | 'advertise-exit-node'
  | 'exit-node-allow-lan-access'
  | 'accept-routes'
  | 'shields-up'
  | 'ssh'
  | 'keep-awake'

export interface Prefs {
  advertiseExitNode: boolean
  exitNodeConfigured: boolean
  exitNodeAllowLan: boolean
  acceptRoutes: boolean
  shieldsUp: boolean
  ssh: boolean
}

export const emptyPrefs: Prefs = {
  advertiseExitNode: false,
  exitNodeConfigured: false,
  exitNodeAllowLan: false,
  acceptRoutes: false,
  shieldsUp: false,
  ssh: false,
}

export async function command(action: ControlAction, ...args: string[]): Promise<string> {
  if (!isKsuWebui()) throw new Error('Open this WebUI in KernelSU, APatch, or a WebUI app.')
  const { errno, stdout, stderr } = await exec(`sh ${ctl} ${action}${args.map((arg) => ` ${shellQuote(arg)}`).join('')}`)
  if (errno !== 0) throw new Error(stderr.trim() || stdout.trim() || `Command failed with exit code ${errno}.`)
  return stdout
}

function isPeer(value: unknown): value is Peer {
  if (!value || typeof value !== 'object') return false
  const peer = value as Record<string, unknown>
  return typeof peer.HostName === 'string' &&
    ['DNSName', 'OS', 'LastSeen'].every((key) => peer[key] == null || typeof peer[key] === 'string') &&
    ['Online', 'ExitNode', 'ExitNodeOption'].every((key) => peer[key] == null || typeof peer[key] === 'boolean') &&
    (peer.TailscaleIPs == null || Array.isArray(peer.TailscaleIPs) && peer.TailscaleIPs.every((ip) => typeof ip === 'string'))
}

export function parseBool(output: string): boolean {
  const value = output.trim()
  if (value === 'true') return true
  if (value === 'false') return false
  throw new Error('Tailscale returned an invalid setting.')
}

export function parsePrefs(output: string): Prefs {
  const value: unknown = JSON.parse(output)
  if (!value || typeof value !== 'object') throw new Error('Tailscale returned invalid preferences.')
  const prefs = value as Record<string, unknown>
  const routes = Array.isArray(prefs.AdvertiseRoutes) ? prefs.AdvertiseRoutes : []
  return {
    advertiseExitNode: routes.some((route) => route === '0.0.0.0/0' || route === '::/0'),
    exitNodeConfigured: Boolean(
      (typeof prefs.ExitNodeID === 'string' && prefs.ExitNodeID) ||
      (typeof prefs.ExitNodeIP === 'string' && prefs.ExitNodeIP),
    ),
    exitNodeAllowLan: Boolean(prefs.ExitNodeAllowLANAccess),
    acceptRoutes: Boolean(prefs.RouteAll),
    shieldsUp: Boolean(prefs.ShieldsUp),
    ssh: Boolean(prefs.RunSSH),
  }
}

export function parseStatus(output: string): Status {
  const value: unknown = JSON.parse(output)
  if (!value || typeof value !== 'object') throw new Error('Tailscale returned an invalid status.')
  const status = value as Record<string, unknown>
  if (typeof status.BackendState !== 'string' ||
    ['Version', 'AuthURL'].some((key) => status[key] != null && typeof status[key] !== 'string') ||
    status.Self != null && !isPeer(status.Self) ||
    status.Peer != null && (typeof status.Peer !== 'object' || Array.isArray(status.Peer) || !Object.values(status.Peer).every(isPeer)) ||
    status.Health != null && (!Array.isArray(status.Health) || !status.Health.every((message) => typeof message === 'string'))) {
    throw new Error('Tailscale returned an invalid status.')
  }
  return value as Status
}

export function authURL(value: string): string {
  const url = new URL(value)
  if (url.protocol !== 'https:' || url.username || url.password) throw new Error('Invalid sign-in URL.')
  return url.href
}

export async function openLogin(value: string): Promise<void> {
  const url = authURL(value)
  const { errno, stderr } = await exec(`am start -a android.intent.action.VIEW -d ${shellQuote(url)}`)
  if (errno !== 0) throw new Error(stderr.trim() || 'Could not open the sign-in page.')
}

export async function copyText(value: string): Promise<void> {
  try {
    await navigator.clipboard.writeText(value)
    return
  } catch {}
  const focused = document.activeElement
  const field = document.createElement('textarea')
  field.value = value
  field.setAttribute('readonly', '')
  field.setAttribute('aria-hidden', 'true')
  field.style.position = 'fixed'
  field.style.opacity = '0'
  document.body.append(field)
  try {
    field.select()
    if (!document.execCommand('copy')) throw new Error('Could not copy. Touch and hold the text to copy it.')
  } finally {
    field.remove()
    if (focused instanceof HTMLElement) focused.focus({ preventScroll: true })
  }
}

/** The MagicDNS label, which is what other devices type to reach this one. */
export function machineName(peer: Peer): string {
  return peer.DNSName?.split('.')[0] || peer.HostName || 'Unnamed device'
}

/** Rough age of a timestamp, or an empty string when Tailscale has none. */
export function lastSeen(value: string | undefined, now = Date.now()): string {
  const time = value ? Date.parse(value) : NaN
  if (!Number.isFinite(time) || time <= 0) return ''
  const minutes = Math.max(0, Math.round((now - time) / 60000))
  if (minutes < 1) return 'just now'
  if (minutes < 60) return `${minutes} min ago`
  const hours = Math.round(minutes / 60)
  if (hours < 24) return `${hours} h ago`
  const days = Math.round(hours / 24)
  if (days < 30) return days === 1 ? 'yesterday' : `${days} days ago`
  return new Date(time).toLocaleDateString(undefined, { day: 'numeric', month: 'short', year: 'numeric' })
}

const osNames: Record<string, string> = { linux: 'Linux', windows: 'Windows', android: 'Android', ios: 'iOS', macos: 'macOS', freebsd: 'FreeBSD', openbsd: 'OpenBSD', tvos: 'tvOS', js: 'Browser' }

/** Human name for the OS string Tailscale reports. */
export function osLabel(os: string | undefined): string {
  if (!os) return 'Unknown OS'
  return osNames[os.toLowerCase()] ?? os
}

export type DeviceKind = 'phone' | 'tv' | 'computer'

/** Rough device shape from the OS, for the row icon. */
export function deviceKind(os: string | undefined): DeviceKind {
  const value = os?.toLowerCase()
  if (value === 'android' || value === 'ios') return 'phone'
  if (value === 'tvos') return 'tv'
  return 'computer'
}
