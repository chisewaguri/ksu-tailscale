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
  settings: 'M19.14 12.94c.04-.3.06-.61.06-.94 0-.32-.02-.64-.07-.94l2.03-1.58a.49.49 0 0 0 .12-.61l-1.92-3.32a.49.49 0 0 0-.59-.22l-2.39.96c-.5-.38-1.03-.7-1.62-.94l-.36-2.54a.48.48 0 0 0-.48-.41h-3.84c-.24 0-.43.17-.47.41l-.36 2.54c-.59.24-1.13.57-1.62.94l-2.39-.96a.49.49 0 0 0-.59.22L2.74 8.87a.48.48 0 0 0 .12.61l2.03 1.58c-.05.3-.09.63-.09.94s.02.64.07.94l-2.03 1.58a.49.49 0 0 0-.12.61l1.92 3.32c.12.22.37.29.59.22l2.39-.96c.5.38 1.03.7 1.62.94l.36 2.54c.05.24.24.41.48.41h3.84c.24 0 .44-.17.47-.41l.36-2.54c.59-.24 1.13-.56 1.62-.94l2.39.96c.22.08.47 0 .59-.22l1.92-3.32a.48.48 0 0 0-.12-.61l-2.01-1.58zM12 15.6A3.6 3.6 0 1 1 12 8.4a3.6 3.6 0 0 1 0 7.2z',
  phone: 'M17 1.01 7 1c-1.1 0-2 .9-2 2v18c0 1.1.9 2 2 2h10c1.1 0 2-.9 2-2V3c0-1.1-.9-1.99-2-1.99zM17 19H7V5h10v14z',
  computer: 'M20 18c1.1 0 1.99-.9 1.99-2L22 6c0-1.1-.9-2-2-2H4c-1.1 0-2 .9-2 2v10c0 1.1.9 2 2 2H0v2h24v-2h-4zM4 6h16v10H4V6z',
  tv: 'M21 3H3c-1.1 0-2 .9-2 2v12c0 1.1.9 2 2 2h5v2h8v-2h5c1.1 0 1.99-.9 1.99-2L23 5c0-1.1-.9-2-2-2zm0 14H3V5h18v12z',
  copy: 'M16 1H4c-1.1 0-2 .9-2 2v14h2V3h12V1zm3 4H8c-1.1 0-2 .9-2 2v14c0 1.1.9 2 2 2h11c1.1 0 2-.9 2-2V7c0-1.1-.9-2-2-2zm0 16H8V7h11v14z',
  chevron: 'M10 6 8.59 7.41 13.17 12l-4.58 4.59L10 18l6-6z',
  back: 'M20 11H7.83l5.59-5.59L12 4l-8 8 8 8 1.41-1.41L7.83 13H20v-2z',
  expand: 'M16.59 8.59 12 13.17 7.41 8.59 6 10l6 6 6-6z',
  check: 'M9 16.17 4.83 12l-1.42 1.41L9 19 21 7l-1.41-1.41z',
}

type Tone = 'good' | 'busy' | 'warn' | 'off'
type Page = 'home' | 'settings' | 'log'
type DialogKind = 'rename' | 'exit-node'
interface HistoryState { page?: Page; dialog?: DialogKind }

const states: Record<string, { title: string; tone: Tone; hint?: string }> = {
  Running: { title: 'Connected', tone: 'good' },
  Unreachable: { title: "Can't reach Tailscale", tone: 'warn', hint: 'Check your internet connection.' },
  DaemonStopped: { title: 'Disconnected', tone: 'off' },
  Stopped: { title: 'Disconnected', tone: 'off' },
  NeedsLogin: { title: 'Not signed in', tone: 'warn' },
  NeedsMachineAuth: { title: 'Waiting for approval', tone: 'warn', hint: 'Approve this device in the Tailscale admin console, or ask your admin.' },
  Starting: { title: 'Connecting', tone: 'busy' },
  NoState: { title: 'Connecting', tone: 'busy' },
}

const labels = {
  dns: 'MagicDNS',
  routes: 'Accept subnet routes',
  exitNode: 'Run as exit node',
  ssh: 'Tailscale SSH',
  shields: 'Block incoming connections',
  awake: 'Keep awake',
}

function Icon({ d }: { d: string }) {
  return <svg viewBox="0 0 24 24" aria-hidden="true"><path d={d} /></svg>
}

function Row({ label, value, warn, disabled, onClick }: { label: string; value?: string; warn?: boolean; disabled?: boolean; onClick: () => void }) {
  return <button className="row" disabled={disabled} onClick={onClick}>
    <span>{label}</span>
    <span className={warn ? 'value warn' : 'value'}>{value}</span>
    <Icon d={icons.chevron} />
  </button>
}

function CopyRow({ label, value, bare, onCopy }: { label: string; value: string; bare?: boolean; onCopy: (value: string, label: string) => void }) {
  return <button className="row copy-row" onClick={() => onCopy(value, label)} aria-label={`Copy ${label} ${value}`}>
    {!bare && <span>{label}</span>}
    <span className="value">{value}</span>
    <Icon d={icons.copy} />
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

function SettingSwitch({ label, hint, monoHint, checked, disabled, onToggle }: { label: string; hint?: string; monoHint?: boolean; checked: boolean; disabled: boolean; onToggle: (next: boolean) => void }) {
  return <div className="setting">
    <dt>
      <span className="setting-label">{label}</span>
      {hint && <small className={monoHint ? 'setting-hint mono' : 'setting-hint'}>{hint}</small>}
    </dt>
    <dd>
      <ControlledSwitch label={hint ? `${label}. ${hint}` : label} checked={checked} disabled={disabled} onToggle={onToggle} />
    </dd>
  </div>
}

function PeerRow({ peer, open, onToggle, onCopy }: { peer: Peer; open: boolean; onToggle: () => void; onCopy: (value: string, label: string) => void }) {
  const ipv4 = peer.TailscaleIPs?.find((ip) => !ip.includes(':'))
  const ipv6 = peer.TailscaleIPs?.find((ip) => ip.includes(':'))
  const fqdn = peer.DNSName?.replace(/\.$/, '')
  return <li className={`${peer.Online ? 'online' : 'offline'}${open ? ' open' : ''}`}>
    <button className="row peer-row" aria-expanded={open} onClick={onToggle}>
      <span className="avatar" aria-hidden="true"><Icon d={icons[deviceKind(peer.OS)]} />{peer.Online && <i />}</span>
      <span className="peer">
        <span className="peer-name">{machineName(peer)}</span>
        <small>{osLabel(peer.OS)}{peer.Online && ipv4 && <> &middot; <span className="mono">{ipv4}</span></>}</small>
      </span>
      {!peer.Online && <span className="value">{lastSeen(peer.LastSeen)}</span>}
      <Icon d={icons.expand} />
    </button>
    {open && <div className="peer-details">
      {fqdn && <CopyRow bare label="Name" value={fqdn} onCopy={onCopy} />}
      {ipv4 && <CopyRow bare label="IPv4" value={ipv4} onCopy={onCopy} />}
      {ipv6 && <CopyRow bare label="IPv6" value={ipv6} onCopy={onCopy} />}
    </div>}
  </li>
}

function exitNodeTarget(peer: Peer): string {
  return peer.TailscaleIPs?.find((ip) => !ip.includes(':')) ?? peer.TailscaleIPs?.[0] ?? machineName(peer)
}

function App() {
  const [page, setPage] = useState<Page>('home')
  const [status, setStatus] = useState<Status>()
  const [prefs, setPrefs] = useState<Prefs>(emptyPrefs)
  const [keepAwake, setKeepAwake] = useState(false)
  const [log, setLog] = useState<string>()
  const [busy, setBusy] = useState(false)
  const [pendingAction, setPendingAction] = useState<'connect' | 'disconnect' | ''>('')
  const [change, setChange] = useState<{ name: ControlAction; want?: boolean }>()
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
  const queuedPoll = useRef(false)
  const pageRef = useRef<Page>(page)
  pageRef.current = page

  async function run(task: () => Promise<unknown>, quiet = false) {
    if (locked.current) return
    if (quiet && polling.current) {
      queuedPoll.current = true
      return
    }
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
      if (quiet) {
        polling.current = undefined
        if (queuedPoll.current && !locked.current && document.visibilityState === 'visible') {
          queuedPoll.current = false
          void run(refresh, true)
        } else {
          queuedPoll.current = false
        }
      } else {
        locked.current = false
        setBusy(false)
      }
    }
  }

  async function refresh(includeStatus = false) {
    const activePage = pageRef.current
    if (activePage === 'log' && !includeStatus) {
      try {
        const lines = await command('log')
        // New text would drop the user's selection.
        if (document.getSelection()?.isCollapsed !== false) setLog(lines)
        setRefreshError('')
      } catch (cause) {
        setRefreshError(cause instanceof Error ? cause.message : String(cause))
      }
      return
    }
    const [statusResult, prefsResult, awakeResult, logResult] = await Promise.allSettled([
      command('status'),
      command('prefs'),
      activePage === 'settings' ? command('keep-awake') : Promise.resolve(undefined),
      activePage === 'log' ? command('log') : Promise.resolve(undefined),
    ])
    let next: Status
    try {
      if (statusResult.status === 'rejected') throw statusResult.reason
      next = parseStatus(statusResult.value)
      setStatus(next)
    } catch (cause) {
      setStatus(undefined)
      setRefreshError(cause instanceof Error ? cause.message : String(cause))
      return
    }
    try {
      if (next.BackendState === 'DaemonStopped') {
        setPrefs(emptyPrefs)
      } else {
        if (prefsResult.status === 'rejected') throw prefsResult.reason
        setPrefs(parsePrefs(prefsResult.value))
      }
      if (awakeResult.status === 'rejected') throw awakeResult.reason
      if (awakeResult.value !== undefined) setKeepAwake(parseBool(awakeResult.value))
      if (logResult.status === 'rejected') throw logResult.reason
      if (logResult.value !== undefined && document.getSelection()?.isCollapsed !== false) setLog(logResult.value)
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
    window.history.replaceState({ page: 'home' } satisfies HistoryState, '')
    const onPopState = (event: PopStateEvent) => {
      const next = (event.state ?? { page: 'home' }) as HistoryState
      if (next.dialog !== 'rename' && renameDialog.current?.open) renameDialog.current.close()
      if (next.dialog !== 'exit-node' && exitNodeDialog.current?.open) exitNodeDialog.current.close()
      setPage(next.page ?? 'home')
    }
    window.addEventListener('popstate', onPopState)
    return () => window.removeEventListener('popstate', onPopState)
  }, [])

  function navigate(next: Page) {
    window.history.pushState({ page: next } satisfies HistoryState, '')
    setPage(next)
    window.scrollTo(0, 0)
  }

  const heading = useRef<HTMLHeadingElement>(null)
  const shownPage = useRef(page)
  useEffect(() => {
    if (shownPage.current !== page) heading.current?.focus({ preventScroll: true })
    shownPage.current = page
  }, [page])

  // The newest lines are at the end, so start there.
  const logReady = page === 'log' && log !== undefined
  useEffect(() => {
    if (logReady) window.scrollTo(0, document.body.scrollHeight)
  }, [logReady])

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

  const state = status?.BackendState
  const running = state === 'Running'
  const stopped = state === 'DaemonStopped'
  const self = status?.Self
  // A removed device asks to sign in again while BackendState stays Running.
  const signingIn = Boolean(status?.AuthURL) && (state === 'NeedsLogin' || state === 'Running')
  const turnedOn = running || state === 'Starting' || state === 'NeedsMachineAuth'
  // tailscaled keeps BackendState Running without internet. Self.Online tracks
  // whether it still has a live session with the control server.
  const unreachable = running && self?.Online === false
  const needsSignIn = signingIn || state === 'NeedsLogin'
  const live = running && !needsSignIn
  const known = needsSignIn ? states.NeedsLogin : unreachable ? states.Unreachable : states[state ?? '']
  const title = pendingAction === 'connect'
    ? 'Connecting'
    : pendingAction === 'disconnect'
      ? 'Disconnecting'
      : (known?.title ?? (status ? String(state) : refreshError ? 'Unavailable' : 'Checking'))
  const tone: Tone = pendingAction ? 'busy' : (known?.tone ?? 'off')
  const hint = pendingAction ? undefined : known?.hint
  const selfName = self ? machineName(self) : ''
  const selfFqdn = self?.DNSName?.replace(/\.$/, '') ?? ''
  const selfIPv4 = self?.TailscaleIPs?.find((ip) => !ip.includes(':'))
  const selfIPv6 = self?.TailscaleIPs?.find((ip) => ip.includes(':'))

  const allPeers = Object.values(status?.Peer ?? {})
  // Leave out what `tailscale status` leaves out: devices of people this one is shared with, and unused Mullvad servers.
  const listed = Object.entries(status?.Peer ?? {})
    .filter(([, peer]) => !peer.ShareeNode && !(peer.ExitNodeOption && !peer.ExitNode && peer.DNSName?.endsWith('mullvad.ts.net.')))
  const total = listed.length
  const activeExitNode = allPeers.find((peer) => peer.ExitNode)
  const usingExitNode = Boolean(activeExitNode) || prefs.exitNodeConfigured
  const exitNodePeers = allPeers
    .filter((peer) => peer.ExitNodeOption)
    .sort((a, b) => Number(Boolean(b.Online)) - Number(Boolean(a.Online)) || machineName(a).localeCompare(machineName(b)))
  const exitNodeActive = prefs.advertiseExitNode && Boolean(self?.ExitNodeOption)
  const exitNodeValue = prefs.advertiseExitNode
    ? (exitNodeActive ? 'On' : 'Needs approval')
    : activeExitNode
      ? (activeExitNode.Online ? machineName(activeExitNode) : `${machineName(activeExitNode)} is offline`)
      : usingExitNode ? 'Unavailable' : 'None'
  const exitNodeWarn = prefs.advertiseExitNode ? !exitNodeActive : usingExitNode && !activeExitNode?.Online
  const exitNodeHint = usingExitNode && !prefs.advertiseExitNode
    ? 'Unavailable while using an exit node'
    : prefs.advertiseExitNode && !exitNodeActive
      ? 'Needs approval in the admin console'
      : undefined
  // Shields up drops the connection before Tailscale SSH sees it.
  const sshBlocked = prefs.ssh && prefs.shieldsUp
  const sshHint = sshBlocked ? 'Blocked by the switch below' : prefs.ssh && selfName ? `ssh root@${selfName}` : undefined
  const needle = query.trim().toLowerCase()
  const matches = (peer: Peer) => !needle || [machineName(peer), peer.HostName, peer.DNSName, peer.OS, osLabel(peer.OS), ...(peer.TailscaleIPs ?? [])]
    .some((value) => value?.toLowerCase().includes(needle))
  const peers = listed.filter(([, peer]) => matches(peer))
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
        const next = await refresh(true)
        if (!next) return
        if (name === 'connect' && next.BackendState === 'NeedsLogin' && next.AuthURL) await openLogin(next.AuthURL)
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

  async function copy(value: string, label: string) {
    setError('')
    try {
      await copyText(value)
      setNotice(`${label} copied`)
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : String(cause))
    }
  }

  function openRename() {
    setDraftName(self?.HostName && self.HostName !== 'localhost' ? self.HostName : selfName)
    openDialog('rename')
  }

  function rename() {
    const name = draftName.trim()
    if (!name) return
    closeDialog('rename')
    applyChange('rename', name)
  }

  function applyChange(name: ControlAction, value: string, want?: boolean) {
    void run(async () => {
      setChange({ name, want })
      try {
        await command(name, value)
        await refresh(true)
      } finally {
        setChange(undefined)
      }
    })
  }

  const toggleSetting = (name: ControlAction, want: boolean) => applyChange(name, want ? 'on' : 'off', want)
  // Show where a switch is heading while its command runs.
  const shown = (name: ControlAction, current: boolean) => change?.name === name ? change.want ?? current : current

  function selectExitNode(peer?: Peer) {
    closeDialog('exit-node')
    applyChange('exit-node', peer ? exitNodeTarget(peer) : '')
  }

  const group = (label: string, list: [string, Peer][]) => list.length > 0 && <section className="group" aria-label={label}>
    <h2>{label}<span>{list.length}</span></h2>
    <ul className="card">{list.map(([id, peer]) => <PeerRow key={id} peer={peer} open={openPeer === id} onToggle={() => setOpenPeer(openPeer === id ? '' : id)} onCopy={copy} />)}</ul>
  </section>

  return (
    <>
      <header>
        {page !== 'home' && <button className="icon-button" onClick={() => window.history.back()} aria-label="Back"><Icon d={icons.back} /></button>}
        <h1 ref={heading} tabIndex={-1}>{{ home: self?.DNSName ? selfName : 'Tailscale', settings: 'Settings', log: 'Log' }[page]}</h1>
        {page === 'home' && <button className="icon-button" onClick={() => navigate('settings')} aria-label="Settings"><Icon d={icons.settings} /></button>}
        {page === 'log' && <md-text-button disabled={!log} onClick={() => { if (log) void copy(log, 'Log') }}>Copy</md-text-button>}
      </header>
      <main aria-busy={busy}>
        {refreshError && <div className="error" role="alert"><p>{refreshError}</p><md-text-button disabled={busy} onClick={() => void run(refresh)}>Retry</md-text-button></div>}

        {page === 'home' && <>
          <section className={`hero ${tone}`} aria-labelledby="state-heading">
            <div className="hero-top">
              <h2 id="state-heading" aria-live="polite">{title}</h2>
              {!status && !refreshError && <md-circular-progress indeterminate aria-label="Working" />}
              {status && !needsSignIn && <ControlledSwitch
                label="Tailscale connection"
                checked={pendingAction ? pendingAction === 'connect' : turnedOn}
                disabled={busy || state === 'NoState'}
                onToggle={(want) => action(want ? 'connect' : 'disconnect')}
              />}
            </div>
            {hint && <p>{hint}</p>}
            {live && selfIPv4 && <button className="address mono" onClick={() => void copy(selfIPv4, 'IPv4')} aria-label={`Copy IPv4 ${selfIPv4}`}>{selfIPv4}<Icon d={icons.copy} /></button>}
            {needsSignIn && <md-filled-button disabled={busy} onClick={connectOrSignIn}>Sign in</md-filled-button>}
          </section>

          {live && status?.Health?.length ? <ul className="health" aria-label="Warnings">{status.Health.map((message) => <li key={message}>{message}</li>)}</ul> : null}

          <div className="card">
            {live && (prefs.advertiseExitNode || usingExitNode || exitNodePeers.length > 0) && <Row
              label={prefs.advertiseExitNode ? labels.exitNode : 'Exit node'}
              value={change?.name === 'exit-node' ? 'Changing…' : exitNodeValue}
              warn={exitNodeWarn && !change}
              disabled={busy}
              onClick={() => prefs.advertiseExitNode ? navigate('settings') : openDialog('exit-node')}
            />}
            {live && prefs.shieldsUp && <Row label={labels.shields} value="On" warn onClick={() => navigate('settings')} />}
          </div>

          {live && <>
            {total > 8 && <input className="search" type="search" aria-label="Search devices" value={query} onChange={(event) => setQuery(event.target.value)} placeholder="Search devices" />}
            {group('Online', onlinePeers)}
            {group('Offline', offlinePeers)}
            {peers.length === 0 && <p className="empty">{total ? `No devices match "${query.trim()}"` : 'No other devices to show. Sign in to Tailscale on another device to add it.'}</p>}
          </>}
        </>}

        {page === 'settings' && <>
          {status && !running && <p className="note">Most settings need a connection.</p>}
          {status && !stopped && <>
            <section className="group" aria-labelledby="network-heading">
              <h2 id="network-heading">Network</h2>
              <dl className="card">
              <SettingSwitch label={labels.dns} hint="Reach devices by name (hosts file)" checked={shown('accept-dns', prefs.acceptDNS)} disabled={busy || !running} onToggle={(want) => toggleSetting('accept-dns', want)} />
              <SettingSwitch label={labels.routes} checked={shown('accept-routes', prefs.acceptRoutes)} disabled={busy || !running} onToggle={(want) => toggleSetting('accept-routes', want)} />
              <SettingSwitch label={labels.exitNode} hint={exitNodeHint} checked={shown('advertise-exit-node', prefs.advertiseExitNode)} disabled={busy || !running || (usingExitNode && !prefs.advertiseExitNode)} onToggle={(want) => toggleSetting('advertise-exit-node', want)} />
              </dl>
            </section>
            <section className="group" aria-labelledby="access-heading">
              <h2 id="access-heading">Access to this device</h2>
              <dl className="card">
              <SettingSwitch label={labels.ssh} hint={sshHint} monoHint={!sshBlocked} checked={shown('ssh', prefs.ssh)} disabled={busy || !running} onToggle={(want) => toggleSetting('ssh', want)} />
              <SettingSwitch label={labels.shields} checked={shown('shields-up', prefs.shieldsUp)} disabled={busy || !running} onToggle={(want) => toggleSetting('shields-up', want)} />
              <SettingSwitch label={labels.awake} hint="Prevents deep sleep, costs battery" checked={shown('keep-awake', keepAwake)} disabled={busy} onToggle={(want) => toggleSetting('keep-awake', want)} />
              </dl>
            </section>
          </>}
          <section className="group" aria-labelledby="device-heading">
            <h2 id="device-heading">This device</h2>
            <div className="card">
              {selfName && !stopped && <Row label="Name" value={change?.name === 'rename' ? 'Changing…' : selfFqdn || selfName} disabled={busy} onClick={openRename} />}
              {selfIPv6 && <CopyRow label="IPv6" value={selfIPv6} onCopy={copy} />}
              <Row label="Log" onClick={() => navigate('log')} />
              {status?.Version && <div className="row"><span>Tailscale version</span><span className="value">{status.Version.split('-')[0]}</span></div>}
              <div className="setting"><div><span className="setting-label">Background service</span><small className="setting-hint">Starts again on connect or reboot</small></div><md-text-button disabled={busy || !status} onClick={() => action(stopped ? 'start' : 'stop')}>{stopped ? 'Start' : 'Stop'}</md-text-button></div>
            </div>
          </section>
        </>}

        {page === 'log' && <pre tabIndex={0} aria-label="Daemon log">{log === undefined ? 'Loading' : log || 'No log yet'}</pre>}
      </main>

      <dialog ref={renameDialog} aria-labelledby="rename-heading" onCancel={(event) => { event.preventDefault(); closeDialog('rename') }} onClose={() => setDraftName('')}>
        <h2 id="rename-heading">Rename device</h2>
        <input className="search" autoFocus aria-label="Device name" value={draftName} maxLength={63} onChange={(event) => setDraftName(event.target.value)} onKeyDown={(event) => { if (event.key === 'Enter') rename() }} />
        <div className="dialog-actions">
          <md-text-button onClick={() => closeDialog('rename')}>Cancel</md-text-button>
          <md-filled-tonal-button disabled={!draftName.trim()} onClick={rename}>Save</md-filled-tonal-button>
        </div>
      </dialog>

      <dialog ref={exitNodeDialog} aria-labelledby="exit-node-heading" onCancel={(event) => { event.preventDefault(); closeDialog('exit-node') }}>
        <h2 id="exit-node-heading" tabIndex={-1} autoFocus>Exit node</h2>
        <p>Send internet traffic through another device.</p>
        <ul className="picker">
          <li>
            <button type="button" aria-pressed={!usingExitNode} onClick={() => selectExitNode()}>
              <span>None</span>
              {!usingExitNode && <Icon d={icons.check} />}
            </button>
          </li>
          {exitNodePeers.map((peer) => {
            const name = machineName(peer)
            const active = Boolean(peer.ExitNode)
            return <li key={exitNodeTarget(peer)}>
              <button type="button" aria-pressed={active} onClick={() => selectExitNode(peer)}>
                <span>{name}</span>
                {!peer.Online && <small>Offline</small>}
                {active && <Icon d={icons.check} />}
              </button>
            </li>
          })}
        </ul>
        {(usingExitNode || prefs.exitNodeAllowLan) && <dl className="card"><SettingSwitch
          label="Allow local network access"
          checked={shown('exit-node-allow-lan-access', prefs.exitNodeAllowLan)}
          disabled={busy || !running}
          onToggle={(want) => toggleSetting('exit-node-allow-lan-access', want)}
        /></dl>}
        {error && <p className="dialog-error" role="alert">{error}</p>}
        <div className="dialog-actions">
          <md-text-button onClick={() => closeDialog('exit-node')}>Close</md-text-button>
        </div>
      </dialog>

      <div className="notice" role="status" aria-live="polite">{!error && notice}</div>
      {error && <div className="notice failed" role="alert"><p>{error}</p><md-text-button onClick={() => setError('')}>Dismiss</md-text-button></div>}
    </>
  )
}

createRoot(document.getElementById('root')!).render(<App />)
