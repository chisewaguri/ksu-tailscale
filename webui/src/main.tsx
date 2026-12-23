import { useEffect, useRef, useState } from 'react'
import type { DetailedHTMLProps, FormEvent, HTMLAttributes } from 'react'
import { createRoot } from 'react-dom/client'
import '@material/web/button/filled-button.js'
import '@material/web/button/filled-tonal-button.js'
import '@material/web/button/text-button.js'
import '@material/web/progress/circular-progress.js'
import '@material/web/switch/switch.js'
import { command, copyText, deviceKind, emptyPrefs, lastSeen, machineName, openLogin, osLabel, parseBool, parsePrefs, parseStatus } from './api'
import type { ControlAction, Peer, Prefs, Status } from './api'
import './style.css'

type MaterialElement = DetailedHTMLProps<HTMLAttributes<HTMLElement>, HTMLElement> & { disabled?: boolean; indeterminate?: boolean }
type SwitchElement = DetailedHTMLProps<HTMLAttributes<HTMLElement>, HTMLElement> & { disabled?: boolean; selected?: boolean }
declare module 'react' {
  namespace JSX {
    interface IntrinsicElements {
      'md-filled-button': MaterialElement
      'md-filled-tonal-button': MaterialElement
      'md-text-button': MaterialElement
      'md-circular-progress': MaterialElement
      'md-switch': SwitchElement
    }
  }
}

const icons = {
  overview: 'M10 20v-6h4v6h5v-8h3L12 3 2 12h3v8z',
  devices: 'M4 6h18V4H4c-1.1 0-2 .9-2 2v11H0v3h14v-3H4V6zm19 2h-6c-.55 0-1 .45-1 1v10c0 .55.45 1 1 1h6c.55 0 1-.45 1-1V9c0-.55-.45-1-1-1zm-1 9h-4v-7h4v7z',
  log: 'M14 2H6c-1.1 0-1.99.9-1.99 2L4 20c0 1.1.89 2 1.99 2H18c1.1 0 2-.9 2-2V8l-6-6zm2 16H8v-2h8v2zm0-4H8v-2h8v2zm-3-5V3.5L18.5 9H13z',
  edit: 'M3 17.25V21h3.75L17.81 9.94l-3.75-3.75L3 17.25zM20.71 7.04a1 1 0 0 0 0-1.41l-2.34-2.34a1 1 0 0 0-1.41 0l-1.83 1.83 3.75 3.75 1.83-1.83z',
  copy: 'M16 1H4c-1.1 0-2 .9-2 2v14h2V3h12V1zm3 4H8c-1.1 0-2 .9-2 2v14c0 1.1.9 2 2 2h11c1.1 0 2-.9 2-2V7c0-1.1-.9-2-2-2zm0 16H8V7h11v14z',
  chevron: 'M10 6 8.59 7.41 13.17 12l-4.58 4.59L10 18l6-6z',
  back: 'M20 11H7.83l5.59-5.59L12 4l-8 8 8 8 1.41-1.41L7.83 13H20v-2z',
  settings: 'M19.14 12.94c.04-.3.06-.61.06-.94 0-.32-.02-.64-.07-.94l2.03-1.58a.49.49 0 0 0 .12-.61l-1.92-3.32a.49.49 0 0 0-.59-.22l-2.39.96c-.5-.38-1.03-.7-1.62-.94l-.36-2.54a.48.48 0 0 0-.48-.41h-3.84c-.24 0-.43.17-.47.41l-.36 2.54c-.59.24-1.13.57-1.62.94l-2.39-.96a.49.49 0 0 0-.59.22L2.74 8.87a.48.48 0 0 0 .12.61l2.03 1.58c-.05.3-.09.63-.09.94s.02.64.07.94l-2.03 1.58a.49.49 0 0 0-.12.61l1.92 3.32c.12.22.37.29.59.22l2.39-.96c.5.38 1.03.7 1.62.94l.36 2.54c.05.24.24.41.48.41h3.84c.24 0 .44-.17.47-.41l.36-2.54c.59-.24 1.13-.56 1.62-.94l2.39.96c.22.08.47 0 .59-.22l1.92-3.32a.48.48 0 0 0-.12-.61l-2.01-1.58zM12 15.6A3.6 3.6 0 1 1 12 8.4a3.6 3.6 0 0 1 0 7.2z',
  globe: 'M12 2C6.48 2 2 6.48 2 12s4.48 10 10 10 10-4.48 10-10S17.52 2 12 2zm-1 17.93c-3.95-.49-7-3.85-7-7.93 0-.62.08-1.21.21-1.79L9 15v1c0 1.1.9 2 2 2v1.93zm6.9-2.54c-.26-.81-1-1.39-1.9-1.39h-1v-3c0-.55-.45-1-1-1H8v-2h2c.55 0 1-.45 1-1V7h2c1.1 0 2-.9 2-2v-.41c2.93 1.19 5 4.06 5 7.41 0 2.08-.8 3.97-2.1 5.39z',
  expand: 'M16.59 8.59 12 13.17 7.41 8.59 6 10l6 6 6-6z',
  phone: 'M17 1.01 7 1c-1.1 0-2 .9-2 2v18c0 1.1.9 2 2 2h10c1.1 0 2-.9 2-2V3c0-1.1-.9-1.99-2-1.99zM17 19H7V5h10v14z',
  computer: 'M20 18c1.1 0 1.99-.9 1.99-2L22 6c0-1.1-.9-2-2-2H4c-1.1 0-2 .9-2 2v10c0 1.1.9 2 2 2H0v2h24v-2h-4zM4 6h16v10H4V6z',
  tv: 'M21 3H3c-1.1 0-2 .9-2 2v12c0 1.1.9 2 2 2h5v2h8v-2h5c1.1 0 1.99-.9 1.99-2L23 5c0-1.1-.9-2-2-2zm0 14H3V5h18v12z',
}

type Tone = 'good' | 'busy' | 'warn' | 'off'
type Page = 'overview' | 'devices' | 'settings' | 'log'
type DialogKind = 'rename' | 'exit-node'
interface HistoryState { page?: Page; dialog?: DialogKind }

const states: Record<string, { title: string; tone: Tone; hint?: string }> = {
  Running: { title: 'Connected', tone: 'good' },
  Unreachable: { title: 'No contact', tone: 'warn', hint: 'Tailscale cannot reach its servers. If you removed this device, disconnect and connect again to sign in.' },
  DaemonStopped: { title: 'Disconnected', tone: 'off' },
  Stopped: { title: 'Disconnected', tone: 'off' },
  NeedsLogin: { title: 'Not signed in', tone: 'warn' },
  NeedsMachineAuth: { title: 'Waiting for approval', tone: 'warn', hint: 'Approve this device in the Tailscale admin console.' },
  Starting: { title: 'Connecting', tone: 'busy' },
  NoState: { title: 'Starting', tone: 'busy' },
}

function Icon({ d }: { d: string }) {
  return <svg viewBox="0 0 24 24" aria-hidden="true"><path d={d} /></svg>
}

function Address({ ip, label, disabled, onCopy }: { ip: string; label: string; disabled: boolean; onCopy: (ip: string) => void }) {
  return <button className="address" disabled={disabled} onClick={() => onCopy(ip)} aria-label={`Copy ${label} address ${ip}`}>
    <span className="mono">{ip}</span><Icon d={icons.copy} />
  </button>
}

function ControlledSwitch({ label, checked, disabled, onToggle }: { label: string; checked: boolean; disabled: boolean; onToggle: (next: boolean) => void }) {
  const ref = useRef<HTMLElement>(null)
  useEffect(() => {
    // md-switch binds the checked attribute, not the property, so keep its inner input synced after clicks.
    const input = ref.current?.shadowRoot?.querySelector('input')
    if (input) input.checked = checked
  }, [checked])
  function handleChange(event: FormEvent<HTMLElement>) {
    const control = event.currentTarget as HTMLElement & { selected: boolean }
    control.selected = checked
    const input = control.shadowRoot?.querySelector('input')
    if (input) input.checked = checked
    onToggle(!checked)
  }
  return <md-switch ref={ref} selected={checked} disabled={disabled} aria-label={label} onChange={handleChange} />
}

function SettingSwitch({ label, hint, checked, disabled, onToggle }: { label: string; hint: string; checked: boolean; disabled: boolean; onToggle: (next: boolean) => void }) {
  return <div className="setting">
    <dt>
      <span className="setting-label">{label}</span>
      <small className="setting-hint">{hint}</small>
    </dt>
    <dd>
      <ControlledSwitch label={label} checked={checked} disabled={disabled} onToggle={onToggle} />
    </dd>
  </div>
}

function PeerRow({ peer, busy, open, onToggle, onCopy, state }: { peer: Peer; busy: boolean; open: boolean; onToggle: () => void; onCopy: (value: string, label: string) => void; state?: string }) {
  const name = machineName(peer)
  const ipv4 = peer.TailscaleIPs?.find((ip) => !ip.includes(':'))
  const ipv6 = peer.TailscaleIPs?.find((ip) => ip.includes(':'))
  const fqdn = peer.DNSName?.replace(/\.$/, '')
  const copies: [string, string, string | undefined][] = [['Name', 'Name', fqdn], ['IPv4', 'Address', ipv4], ['IPv6', 'Address', ipv6]]
  return <li className={`${peer.Online ? 'online' : 'offline'}${open ? ' open' : ''}`}>
    <button className="peer-row" aria-expanded={open} onClick={onToggle}>
      <span className="avatar" aria-hidden="true"><Icon d={icons[deviceKind(peer.OS)]} /><i /></span>
      <span className="peer">
        <strong>{name}</strong>
        <small>{osLabel(peer.OS)}{ipv4 && <> &middot; <span className="mono">{ipv4}</span></>}</small>
      </span>
      <span className="peer-state">{state ?? (peer.Online ? 'Online' : lastSeen(peer.LastSeen) || 'Offline')}</span>
      <Icon d={icons.expand} />
    </button>
    {open && <div className="peer-actions">
      {peer.ExitNode && <p>Exit node in use</p>}
      {peer.ExitNodeOption && !peer.ExitNode && <p>Exit node available</p>}
      {copies.map(([label, noun, value]) => value && <button key={label} className="copy-row" disabled={busy} onClick={() => onCopy(value, noun)}>
        <span><small>{label}</small><span className={label === 'Name' ? '' : 'mono'}>{value}</span></span><Icon d={icons.copy} />
      </button>)}
    </div>}
  </li>
}

function exitNodeTarget(peer: Peer): string {
  return peer.TailscaleIPs?.find((ip) => !ip.includes(':')) ?? peer.TailscaleIPs?.[0] ?? machineName(peer)
}

function App() {
  const [page, setPage] = useState<Page>('overview')
  const [status, setStatus] = useState<Status>()
  const [prefs, setPrefs] = useState<Prefs>(emptyPrefs)
  const [keepAwake, setKeepAwake] = useState(false)
  const [log, setLog] = useState<string>()
  const [busy, setBusy] = useState(false)
  const [pendingAction, setPendingAction] = useState<'connect' | 'disconnect' | ''>('')
  const [error, setError] = useState('')
  const [refreshError, setRefreshError] = useState('')
  const [notice, setNotice] = useState('')
  const [query, setQuery] = useState('')
  const [draftName, setDraftName] = useState('')
  const [openPeer, setOpenPeer] = useState('')
  const renameDialog = useRef<HTMLDialogElement>(null)
  const exitNodeDialog = useRef<HTMLDialogElement>(null)
  const locked = useRef(false)
  const polling = useRef<Promise<unknown> | undefined>(undefined)

  async function run(task: () => Promise<unknown>, quiet = false) {
    if (locked.current || quiet && polling.current) return
    if (!quiet) {
      locked.current = true
      setBusy(true)
      setError('')
      setNotice('')
    }
    try {
      if (!quiet) await polling.current?.catch(() => {})
      const operation = task()
      if (quiet) polling.current = operation
      await operation
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : String(cause))
    } finally {
      if (quiet) polling.current = undefined
      else {
        locked.current = false
        setBusy(false)
      }
    }
  }

  async function refresh() {
    let next: Status
    try {
      next = parseStatus(await command('status'))
      setStatus(next)
    } catch (cause) {
      setStatus(undefined)
      setRefreshError(cause instanceof Error ? cause.message : String(cause))
      return
    }
    try {
      if (next.BackendState === 'DaemonStopped') {
        setPrefs(emptyPrefs)
        setKeepAwake(parseBool(await command('keep-awake')))
      } else {
        const [prefsRaw, awakeRaw] = await Promise.all([command('prefs'), command('keep-awake')])
        setPrefs(parsePrefs(prefsRaw))
        setKeepAwake(parseBool(awakeRaw))
      }
      if (page === 'log') setLog(await command('log'))
      setRefreshError('')
    } catch (cause) {
      setRefreshError(cause instanceof Error ? cause.message : String(cause))
    }
    return next
  }

  useEffect(() => {
    const update = () => {
      if (document.visibilityState === 'visible') void run(refresh, true)
    }
    update()
    const interval = window.setInterval(update, 5000)
    document.addEventListener('visibilitychange', update)
    return () => {
      window.clearInterval(interval)
      document.removeEventListener('visibilitychange', update)
    }
  }, [page])

  useEffect(() => {
    if (!notice) return
    const timeout = window.setTimeout(() => setNotice(''), 4000)
    return () => window.clearTimeout(timeout)
  }, [notice])

  // Sync views and dialogs with browser history so Android's back gesture returns
  // to the previous view or closes an open dialog instead of exiting the WebUI.
  useEffect(() => {
    window.history.replaceState({ page: 'overview' } satisfies HistoryState, '')
    const onPopState = (event: PopStateEvent) => {
      const next = (event.state ?? { page: 'overview' }) as HistoryState
      if (next.dialog !== 'rename' && renameDialog.current?.open) renameDialog.current.close()
      if (next.dialog !== 'exit-node' && exitNodeDialog.current?.open) exitNodeDialog.current.close()
      setPage(next.page ?? 'overview')
    }
    window.addEventListener('popstate', onPopState)
    return () => window.removeEventListener('popstate', onPopState)
  }, [])

  function navigate(next: Page) {
    if (next === page) return
    if (next === 'overview') {
      const current = window.history.state as HistoryState | null
      setPage('overview')
      if (current?.page && current.page !== 'overview') window.history.back()
      return
    }
    if (page === 'overview') window.history.pushState({ page: next } satisfies HistoryState, '')
    else window.history.replaceState({ page: next } satisfies HistoryState, '')
    setPage(next)
  }

  function openDialog(kind: DialogKind) {
    const dialog = kind === 'rename' ? renameDialog.current : exitNodeDialog.current
    if (!dialog || dialog.open) return
    window.history.pushState({ page, dialog: kind } satisfies HistoryState, '')
    dialog.showModal()
  }

  function closeDialog(kind: DialogKind) {
    const dialog = kind === 'rename' ? renameDialog.current : exitNodeDialog.current
    if (dialog?.open) dialog.close()
    const current = window.history.state as HistoryState | null
    if (current?.dialog === kind) window.history.back()
  }

  const problem = error || refreshError
  const state = status?.BackendState
  const running = state === 'Running'
  const stopped = state === 'DaemonStopped'
  const self = status?.Self
  // A removed device asks to sign in again while BackendState stays Running.
  const signingIn = Boolean(status?.AuthURL) && (state === 'NeedsLogin' || state === 'Running')
  const waiting = state === 'Starting' || state === 'NeedsMachineAuth' || state === 'NoState'
  // tailscaled keeps BackendState Running when the control server stops
  // answering, for example after the device is removed from the tailnet.
  // Self.Online tracks whether it still has a live map session.
  const unreachable = running && self?.Online === false
  const known = signingIn ? states.NeedsLogin : unreachable ? states.Unreachable : states[state ?? '']
  const title = pendingAction === 'connect'
    ? 'Connecting…'
    : pendingAction === 'disconnect'
      ? 'Disconnecting…'
      : (known?.title ?? (status ? String(state) : problem ? 'Unavailable' : 'Checking'))
  const tone: Tone = pendingAction ? 'busy' : (known?.tone ?? 'off')
  const hint = signingIn ? 'Finish signing in in your browser.' : known?.hint
  const selfName = self ? machineName(self) : ''
  const selfFqdn = self?.DNSName?.replace(/\.$/, '') ?? ''
  const tailnet = selfFqdn.includes('.') ? selfFqdn.slice(selfFqdn.indexOf('.') + 1) : selfFqdn

  const allPeers = Object.values(status?.Peer ?? {})
  const total = allPeers.length
  const onlineCount = allPeers.filter((peer) => peer.Online).length
  const activeExitNode = allPeers.find((peer) => peer.ExitNode)
  const usingExitNode = Boolean(activeExitNode) || prefs.exitNodeConfigured
  const exitNodeOnline = Boolean(activeExitNode?.Online)
  const exitNodePeers = allPeers
    .filter((peer) => peer.ExitNodeOption)
    .sort((a, b) => Number(Boolean(b.Online)) - Number(Boolean(a.Online)) || machineName(a).localeCompare(machineName(b)))
  const exitNodeDisabled = busy || !running || prefs.advertiseExitNode || (!usingExitNode && exitNodePeers.length === 0)
  const exitNodeActive = prefs.advertiseExitNode && Boolean(self?.ExitNodeOption)
  const useExitNodeHint = !running
    ? 'Connect to choose one'
    : prefs.advertiseExitNode
      ? 'Stop hosting exit node first'
      : activeExitNode
        ? (activeExitNode.Online ? `Using ${machineName(activeExitNode)}` : `${machineName(activeExitNode)} offline`)
        : prefs.exitNodeConfigured
          ? 'Selected exit node unavailable'
          : exitNodePeers.length === 0
            ? 'None on your tailnet'
            : 'Off'
  const exitNodeHint = !running
    ? 'Connect first'
    : usingExitNode && !prefs.advertiseExitNode
      ? 'Clear exit node first'
      : exitNodeActive
        ? 'Active'
        : prefs.advertiseExitNode
          ? 'Approve in admin console'
          : 'Share this phone’s internet'
  const sshHint = !running
    ? 'Connect first'
    : prefs.ssh
      ? (selfName ? `ssh root@${selfName}` : 'Active on port 22')
      : 'Allow SSH access'
  const enabledSettings = [
    prefs.advertiseExitNode && 'Run as exit node',
    prefs.ssh && 'Tailscale SSH',
    prefs.acceptRoutes && 'Accept subnet routes',
    prefs.shieldsUp && 'Shields up',
    keepAwake && 'Keep awake',
  ].filter(Boolean) as string[]
  const enabledLead = enabledSettings.slice(0, 2).join(', ')
  const enabledExtra = Math.max(0, enabledSettings.length - 2)
  const needle = query.trim().toLowerCase()
  const matches = (peer: Peer) => !needle || [machineName(peer), peer.HostName, peer.DNSName, peer.OS, osLabel(peer.OS), ...(peer.TailscaleIPs ?? [])]
    .some((value) => value?.toLowerCase().includes(needle))
  // tailscaled is a Linux build, so it reports this phone as linux.
  const selfPeer = self && { ...self, OS: 'android', Online: running && !unreachable }
  const selfMatches = selfPeer ? matches(selfPeer) : false
  const peers = Object.entries(status?.Peer ?? {})
    .filter(([, peer]) => matches(peer))
  const onlinePeers = peers.filter(([, peer]) => peer.Online)
    .sort(([, a], [, b]) => machineName(a).localeCompare(machineName(b)))
  // Most recently seen first, so devices that just went offline stay near the top.
  const offlinePeers = peers.filter(([, peer]) => !peer.Online)
    .sort(([, a], [, b]) => (Date.parse(b.LastSeen ?? '') || 0) - (Date.parse(a.LastSeen ?? '') || 0))

  function action(name: 'start' | 'stop' | 'connect' | 'disconnect') {
    void run(async () => {
      if (name === 'connect' || name === 'disconnect') setPendingAction(name)
      try {
        await command(name)
        const next = await refresh()
        if (!next) return
        if (name === 'connect' && next.BackendState === 'NeedsLogin' && next.AuthURL) {
          await openLogin(next.AuthURL)
          setNotice('Finish signing in in your browser.')
        } else {
          setNotice({ stop: 'Tailscale stopped', start: 'Tailscale started', connect: '', disconnect: 'Disconnected' }[name])
        }
      } finally {
        setPendingAction('')
      }
    })
  }

  function connectOrSignIn() {
    const url = status?.AuthURL
    if (signingIn && url) void run(() => openLogin(url))
    else action('connect')
  }

  function copy(value: string, label = 'Address') {
    void run(async () => {
      await copyText(value)
      setNotice(`${label} copied`)
    })
  }

  function openRename() {
    setDraftName(self?.HostName && self.HostName !== 'localhost' ? self.HostName : selfName)
    openDialog('rename')
  }

  function rename() {
    const name = draftName.trim()
    if (!name) return
    closeDialog('rename')
    void run(async () => {
      await command('rename', name)
      await refresh()
      setNotice('Device renamed')
    })
  }

  function toggleSetting(name: ControlAction, want: boolean, onNotice: string, offNotice: string) {
    void run(async () => {
      await command(name, want ? 'on' : 'off')
      const next = await refresh()
      if (!next) return
      if (name === 'advertise-exit-node' && want) {
        setNotice(next.Self?.ExitNodeOption ? onNotice : 'Exit node advertised · approve in admin console')
      } else {
        setNotice(want ? onNotice : offNotice)
      }
    })
  }

  function selectExitNode(peer?: Peer) {
    closeDialog('exit-node')
    void run(async () => {
      await command('exit-node', peer ? exitNodeTarget(peer) : '')
      await refresh()
      setNotice(peer ? `Using ${machineName(peer)} as exit node` : 'Exit node cleared')
    })
  }

  const group = (label: string, list: [string, Peer][]) => list.length > 0 && <div className="group">
    <h3>{label}<span>{list.length}</span></h3>
    <ul className="peers">{list.map(([id, peer]) => <PeerRow key={id} peer={peer} busy={busy} open={openPeer === id} onToggle={() => setOpenPeer(openPeer === id ? '' : id)} onCopy={copy} />)}</ul>
  </div>

  return (
    <>
      <header>
        {page === 'settings' && <button className="icon-button back" onClick={() => navigate('overview')} aria-label="Back"><Icon d={icons.back} /></button>}
        <h1>{{ overview: 'Tailscale', devices: 'Devices', settings: 'Settings', log: 'Log' }[page]}</h1>
        {page === 'overview'
          ? <button className="icon-button" onClick={() => navigate('settings')} aria-label="Settings"><Icon d={icons.settings} /></button>
          : status && <span className={`chip ${tone}`}><i />{title}</span>}
      </header>
      <main aria-busy={busy}>
        {problem && <div className="error" role="alert"><p>{problem}</p><md-text-button disabled={busy} onClick={() => void run(refresh)}>Try again</md-text-button></div>}

        {page === 'overview' && <>
          <section className={`hero ${tone}`} aria-labelledby="device-heading">
            <div className="hero-top">
              <p className="hero-state" aria-live="polite"><i />{title}</p>
              <div className="hero-control">
                {!status && !problem && <md-circular-progress indeterminate aria-label="Working" />}
                {status && !signingIn && <ControlledSwitch
                  label="Tailscale connection"
                  checked={running}
                  disabled={busy || waiting}
                  onToggle={(want) => action(want ? 'connect' : 'disconnect')}
                />}
              </div>
            </div>
            <div className="hero-name">
              <h2 id="device-heading">{selfName || 'This device'}</h2>
              {self && !stopped && <button className="icon-button" disabled={busy} onClick={openRename} aria-label="Rename this device"><Icon d={icons.edit} /></button>}
            </div>
            {running && !signingIn && tailnet && <p className="fqdn">{tailnet}</p>}
            {hint && <p className="hint">{hint}</p>}
            {running && !signingIn && self?.TailscaleIPs?.length ? <div className="addresses">{self.TailscaleIPs.map((ip) => <Address key={ip} ip={ip} label={ip.includes(':') ? 'IPv6' : 'IPv4'} disabled={busy} onCopy={copy} />)}</div> : null}
            {signingIn && <md-filled-button disabled={busy || !status || waiting} onClick={connectOrSignIn}>Sign in</md-filled-button>}
          </section>

          <button
            className={`exit-card${exitNodeOnline ? ' on' : usingExitNode ? ' warn' : ''}`}
            disabled={exitNodeDisabled}
            onClick={() => openDialog('exit-node')}
            aria-label={`Exit node: ${useExitNodeHint}`}
          >
            <span className="exit-icon"><Icon d={icons.globe} /></span>
            <span className="exit-text"><strong>Exit node</strong><small className="exit-hint">{useExitNodeHint}</small></span>
            {!exitNodeDisabled && <Icon d={icons.chevron} />}
          </button>

          {running && enabledSettings.length > 0 && <button
            className="exit-card active-card"
            onClick={() => navigate('settings')}
            aria-label={`Enabled settings: ${enabledSettings.join(', ')}`}
          >
            <span className="exit-icon count" aria-hidden="true">{enabledSettings.length}</span>
            <span className="exit-text">
              <strong>Enabled settings</strong>
              <small className="exit-hint">
                <span className="exit-hint-text">{enabledLead}</span>
                {enabledExtra > 0 && <span className="exit-hint-more">+{enabledExtra}</span>}
              </small>
            </span>
            <Icon d={icons.chevron} />
          </button>}

          {status?.Health?.length ? <ul className="health" aria-label="Warnings">{status.Health.map((message) => <li key={message}>{message}</li>)}</ul> : null}
        </>}

        {page === 'settings' && <>
          {stopped && <p className="stale">Connect to change these settings.</p>}
          {!stopped && <section className="settings-group" aria-labelledby="network-heading">
            <h2 id="network-heading">Network</h2>
            <dl className="settings">
              <SettingSwitch
                label="Run as exit node"
                hint={exitNodeHint}
                checked={prefs.advertiseExitNode}
                disabled={busy || !running || (usingExitNode && !prefs.advertiseExitNode)}
                onToggle={(want) => toggleSetting('advertise-exit-node', want, 'Exit node enabled', 'Exit node disabled')}
              />
              <SettingSwitch
                label="Accept subnet routes"
                hint="Reach LAN subnets"
                checked={prefs.acceptRoutes}
                disabled={busy || !running}
                onToggle={(want) => toggleSetting('accept-routes', want, 'Subnet routes enabled', 'Subnet routes disabled')}
              />
              <SettingSwitch
                label="MagicDNS"
                hint="Reach devices by name"
                checked={prefs.acceptDNS}
                disabled={busy || !running}
                onToggle={(want) => toggleSetting('accept-dns', want, 'MagicDNS enabled', 'MagicDNS disabled')}
              />
              <SettingSwitch
                label="Shields up"
                hint="Block incoming connections"
                checked={prefs.shieldsUp}
                disabled={busy || !running}
                onToggle={(want) => toggleSetting('shields-up', want, 'Shields up enabled', 'Shields up disabled')}
              />
            </dl>
          </section>}

          {!stopped && <section className="settings-group" aria-labelledby="phone-heading">
            <h2 id="phone-heading">This phone</h2>
            <dl className="settings">
              <SettingSwitch
                label="Tailscale SSH"
                hint={sshHint}
                checked={prefs.ssh}
                disabled={busy || !running}
                onToggle={(want) => toggleSetting('ssh', want, 'Tailscale SSH enabled', 'Tailscale SSH disabled')}
              />
              <SettingSwitch
                label="Keep awake"
                hint={keepAwake ? 'Wakelock active' : 'Prevent sleep while connected'}
                checked={keepAwake}
                disabled={busy || !status}
                onToggle={(want) => toggleSetting('keep-awake', want, 'Keep awake enabled', 'Keep awake disabled')}
              />
            </dl>
          </section>}

          <dl className="details">
            <div><dt>Version</dt><dd>{status?.Version?.split('-')[0] ?? '–'}</dd></div>
            <div><dt>Background service</dt><dd><md-text-button disabled={busy || !status} onClick={() => action(stopped ? 'start' : 'stop')}>{stopped ? 'Start' : 'Stop'}</md-text-button></dd></div>
          </dl>
        </>}

        {page === 'devices' && <section aria-label="Devices">
          <input className="search" type="search" aria-label="Search devices" value={query} onChange={(event) => setQuery(event.target.value)} placeholder="Search by name, system or address" />
          {!running && total > 0 && <p className="stale">Not connected. This list may be out of date.</p>}
          {selfMatches && selfPeer && <div className="group">
            <h3>This device</h3>
            <ul className="peers"><PeerRow peer={selfPeer} state={running && !unreachable ? 'Online' : title} busy={busy} open={openPeer === 'self'} onToggle={() => setOpenPeer(openPeer === 'self' ? '' : 'self')} onCopy={copy} /></ul>
          </div>}
          {peers.length
            ? <>{group('Online', onlinePeers)}{group('Offline', offlinePeers)}</>
            : (total > 0 || !selfMatches) && <div className="empty">
              <p>{total ? `Nothing matches “${query.trim()}”` : running ? 'No other devices yet' : 'Connect to see your devices'}</p>
              {!total && !running && status && <md-filled-button disabled={busy || waiting} onClick={() => { navigate('overview'); connectOrSignIn() }}>{signingIn ? 'Sign in' : 'Connect'}</md-filled-button>}
            </div>}
        </section>}

        {page === 'log' && <section aria-label="Log">
          <div className="log-actions"><md-text-button disabled={busy || !log} onClick={() => { if (log) copy(log, 'Log') }}>Copy log</md-text-button></div>
          <pre tabIndex={0} aria-label="Daemon log">{log === undefined ? 'Loading…' : log || 'No log yet'}</pre>
        </section>}
      </main>

      <dialog ref={renameDialog} aria-labelledby="rename-heading" onCancel={(event) => { event.preventDefault(); closeDialog('rename') }} onClose={() => setDraftName('')}>
        <h2 id="rename-heading">Rename device</h2>
        <p>Other devices use this name to reach your phone.</p>
        <input className="search" autoFocus aria-label="Device name" value={draftName} maxLength={63} onChange={(event) => setDraftName(event.target.value)} onKeyDown={(event) => { if (event.key === 'Enter') rename() }} />
        <div className="dialog-actions">
          <md-text-button onClick={() => closeDialog('rename')}>Cancel</md-text-button>
          <md-filled-tonal-button disabled={!draftName.trim()} onClick={rename}>Save</md-filled-tonal-button>
        </div>
      </dialog>

      <dialog ref={exitNodeDialog} aria-labelledby="exit-node-heading" onCancel={(event) => { event.preventDefault(); closeDialog('exit-node') }}>
        <h2 id="exit-node-heading" tabIndex={-1} autoFocus>Exit node</h2>
        <p>Route this phone’s internet traffic through another device.</p>
        <ul className="picker">
          <li>
            <button type="button" aria-pressed={!usingExitNode} onClick={() => selectExitNode()}>
              <span>None</span>
              {!usingExitNode && <small>Active</small>}
            </button>
          </li>
          {exitNodePeers.map((peer) => {
            const name = machineName(peer)
            const active = Boolean(peer.ExitNode)
            return <li key={exitNodeTarget(peer)}>
              <button type="button" aria-pressed={active} onClick={() => selectExitNode(peer)}>
                <span>{name}</span>
                <small>{active ? 'Active' : peer.Online ? 'Online' : 'Offline'}</small>
              </button>
            </li>
          })}
        </ul>
        {(usingExitNode || prefs.exitNodeAllowLan) && <dl className="settings dialog-settings"><SettingSwitch
          label="Allow local network access"
          hint="Keep local Wi-Fi reachable"
          checked={prefs.exitNodeAllowLan}
          disabled={busy || !running}
          onToggle={(want) => toggleSetting('exit-node-allow-lan-access', want, 'Local network access enabled', 'Local network access disabled')}
        /></dl>}
        <div className="dialog-actions">
          <md-text-button onClick={() => closeDialog('exit-node')}>Close</md-text-button>
        </div>
      </dialog>

      <nav aria-label="Main navigation">{(['overview', 'devices', 'log'] as const).map((tab) => <button key={tab} aria-current={page === tab || (tab === 'overview' && page === 'settings') ? 'page' : undefined} onClick={() => navigate(tab)}>
        <span className="nav-icon"><Icon d={icons[tab]} />{tab === 'devices' && running && total > 0 && <b aria-label={`${onlineCount} online`}>{onlineCount}</b>}</span>
        {{ overview: 'Overview', devices: 'Devices', log: 'Log' }[tab]}
      </button>)}</nav>
      <div className="notice" role="status" aria-live="polite">{notice}</div>
    </>
  )
}

createRoot(document.getElementById('root')!).render(<App />)
