import { useEffect, useRef, useState } from 'react'
import type { DetailedHTMLProps, FormEvent, HTMLAttributes } from 'react'
import { createRoot } from 'react-dom/client'
import '@material/web/button/filled-button.js'
import '@material/web/button/filled-tonal-button.js'
import '@material/web/button/text-button.js'
import '@material/web/progress/circular-progress.js'
import '@material/web/switch/switch.js'
import { command, copyText, deviceKind, lastSeen, machineName, openLogin, osLabel, parseBool, parseStatus } from './api'
import type { Peer, Status } from './api'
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
  expand: 'M16.59 8.59 12 13.17 7.41 8.59 6 10l6 6 6-6z',
  phone: 'M17 1.01 7 1c-1.1 0-2 .9-2 2v18c0 1.1.9 2 2 2h10c1.1 0 2-.9 2-2V3c0-1.1-.9-1.99-2-1.99zM17 19H7V5h10v14z',
  computer: 'M20 18c1.1 0 1.99-.9 1.99-2L22 6c0-1.1-.9-2-2-2H4c-1.1 0-2 .9-2 2v10c0 1.1.9 2 2 2H0v2h24v-2h-4zM4 6h16v10H4V6z',
  tv: 'M21 3H3c-1.1 0-2 .9-2 2v12c0 1.1.9 2 2 2h5v2h8v-2h5c1.1 0 1.99-.9 1.99-2L23 5c0-1.1-.9-2-2-2zm0 14H3V5h18v12z',
}

type Tone = 'good' | 'busy' | 'warn' | 'off'
type Page = 'overview' | 'devices' | 'log'

const states: Record<string, { title: string; tone: Tone; hint?: string }> = {
  Running: { title: 'Connected', tone: 'good' },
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

function App() {
  const [page, setPage] = useState<Page>('overview')
  const [status, setStatus] = useState<Status>()
  const [advertiseExitNode, setAdvertiseExitNode] = useState(false)
  const [sshEnabled, setSshEnabled] = useState(false)
  const [keepAwake, setKeepAwake] = useState(false)
  const [log, setLog] = useState<string>()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [refreshError, setRefreshError] = useState('')
  const [notice, setNotice] = useState('')
  const [query, setQuery] = useState('')
  const [draftName, setDraftName] = useState('')
  const [openPeer, setOpenPeer] = useState('')
  const renameDialog = useRef<HTMLDialogElement>(null)
  const exitSwitch = useRef<HTMLElement>(null)
  const sshSwitch = useRef<HTMLElement>(null)
  const awakeSwitch = useRef<HTMLElement>(null)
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
        setAdvertiseExitNode(false)
        setSshEnabled(false)
        setKeepAwake(parseBool(await command('keep-awake')))
      } else {
        const [exitRaw, sshRaw, awakeRaw] = await Promise.all([
          command('advertise-exit-node'),
          command('ssh'),
          command('keep-awake'),
        ])
        setAdvertiseExitNode(parseBool(exitRaw))
        setSshEnabled(parseBool(sshRaw))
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

  useEffect(() => {
    // md-switch binds the checked attribute, not the property, so keep its inner input synced after clicks.
    const exitInput = exitSwitch.current?.shadowRoot?.querySelector('input')
    if (exitInput) exitInput.checked = advertiseExitNode
    const sshInput = sshSwitch.current?.shadowRoot?.querySelector('input')
    if (sshInput) sshInput.checked = sshEnabled
    const awakeInput = awakeSwitch.current?.shadowRoot?.querySelector('input')
    if (awakeInput) awakeInput.checked = keepAwake
  }, [advertiseExitNode, sshEnabled, keepAwake, status?.BackendState, page])

  const problem = error || refreshError
  const state = status?.BackendState
  const running = state === 'Running'
  const stopped = state === 'DaemonStopped'
  const self = status?.Self
  const signingIn = state === 'NeedsLogin' && Boolean(status?.AuthURL)
  const waiting = state === 'Starting' || state === 'NeedsMachineAuth' || state === 'NoState'
  const known = states[state ?? '']
  const title = known?.title ?? (status ? String(state) : problem ? 'Unavailable' : 'Checking')
  const tone: Tone = known?.tone ?? 'off'
  const hint = signingIn ? 'Finish signing in in your browser.' : known?.hint
  const selfName = self ? machineName(self) : ''

  const allPeers = Object.values(status?.Peer ?? {})
  const total = allPeers.length
  const onlineCount = allPeers.filter((peer) => peer.Online).length
  const usingExitNode = allPeers.some((peer) => peer.ExitNode)
  const exitNodeActive = advertiseExitNode && Boolean(self?.ExitNodeOption)
  const exitNodeHint = !running
    ? 'Connect to share this device’s internet'
    : usingExitNode && !advertiseExitNode
      ? 'Turn off your current exit node first'
      : exitNodeActive
        ? 'Active · other devices can route through this phone'
        : advertiseExitNode
          ? 'Approve this device in the Tailscale admin console'
          : 'Route other tailnet devices through this phone'
  const sshHint = !running
    ? 'Connect to enable Tailscale SSH'
    : sshEnabled
      ? (selfName ? `ssh root@${selfName}` : 'Active on port 22')
      : 'Let tailnet devices open a shell on port 22'
  const needle = query.trim().toLowerCase()
  const matches = (peer: Peer) => !needle || [machineName(peer), peer.HostName, peer.DNSName, peer.OS, osLabel(peer.OS), ...(peer.TailscaleIPs ?? [])]
    .some((value) => value?.toLowerCase().includes(needle))
  // tailscaled is a Linux build, so it reports this phone as linux.
  const selfPeer = self && { ...self, OS: 'android', Online: running }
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
      await command(name)
      const next = await refresh()
      if (!next) return
      if (name === 'connect' && next.BackendState === 'NeedsLogin' && next.AuthURL) {
        await openLogin(next.AuthURL)
        setNotice('Finish signing in in your browser.')
      } else {
        setNotice({ stop: 'Tailscale stopped', start: 'Tailscale started', connect: '', disconnect: 'Disconnected' }[name])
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
    renameDialog.current?.showModal()
  }

  function rename() {
    const name = draftName.trim()
    if (!name) return
    renameDialog.current?.close()
    void run(async () => {
      await command('rename', name)
      await refresh()
      setNotice('Device renamed')
    })
  }

  function toggleExitNode(event: FormEvent<HTMLElement>) {
    const control = event.currentTarget as HTMLElement & { selected: boolean }
    const want = !advertiseExitNode
    control.selected = advertiseExitNode
    const input = control.shadowRoot?.querySelector('input')
    if (input) input.checked = advertiseExitNode
    void run(async () => {
      await command('advertise-exit-node', want ? 'on' : 'off')
      const next = await refresh()
      if (!next) return
      setNotice(want ? (next.Self?.ExitNodeOption ? 'Exit node enabled' : 'Exit node advertised · approve in admin console') : 'Exit node disabled')
    })
  }

  function toggleSSH(event: FormEvent<HTMLElement>) {
    const control = event.currentTarget as HTMLElement & { selected: boolean }
    const want = !sshEnabled
    control.selected = sshEnabled
    const input = control.shadowRoot?.querySelector('input')
    if (input) input.checked = sshEnabled
    void run(async () => {
      await command('ssh', want ? 'on' : 'off')
      const next = await refresh()
      if (!next) return
      setNotice(want ? 'Tailscale SSH enabled' : 'Tailscale SSH disabled')
    })
  }

  function toggleKeepAwake(event: FormEvent<HTMLElement>) {
    const control = event.currentTarget as HTMLElement & { selected: boolean }
    const want = !keepAwake
    control.selected = keepAwake
    const input = control.shadowRoot?.querySelector('input')
    if (input) input.checked = keepAwake
    void run(async () => {
      await command('keep-awake', want ? 'on' : 'off')
      const next = await refresh()
      if (!next) return
      setNotice(want ? 'Keep awake enabled' : 'Keep awake disabled')
    })
  }

  const group = (label: string, list: [string, Peer][]) => list.length > 0 && <div className="group">
    <h3>{label}<span>{list.length}</span></h3>
    <ul className="peers">{list.map(([id, peer]) => <PeerRow key={id} peer={peer} busy={busy} open={openPeer === id} onToggle={() => setOpenPeer(openPeer === id ? '' : id)} onCopy={copy} />)}</ul>
  </div>

  return (
    <>
      <header>
        <h1>{page === 'overview' ? 'Tailscale' : page === 'devices' ? 'Devices' : 'Log'}</h1>
        {page !== 'overview' && status && <span className={`chip ${tone}`}><i />{title}</span>}
      </header>
      <main aria-busy={busy}>
        {problem && <div className="error" role="alert"><p>{problem}</p><md-text-button disabled={busy} onClick={() => void run(refresh)}>Try again</md-text-button></div>}

        {page === 'overview' && <>
          <section className={`hero ${tone}`} aria-labelledby="device-heading">
            <div className="hero-top">
              <p className="hero-state" aria-live="polite"><i />{title}</p>
              {(busy || !status && !problem) && <md-circular-progress indeterminate aria-label="Working" />}
            </div>
            <div className="hero-name">
              <h2 id="device-heading">{selfName || 'This device'}</h2>
              {self && !stopped && <button className="icon-button" disabled={busy} onClick={openRename} aria-label="Rename this device"><Icon d={icons.edit} /></button>}
            </div>
            {running && self?.DNSName && <p className="fqdn">{self.DNSName.replace(/\.$/, '')}</p>}
            {hint && <p className="hint">{hint}</p>}
            {running && self?.TailscaleIPs?.length ? <div className="addresses">{self.TailscaleIPs.map((ip) => <Address key={ip} ip={ip} label="your" disabled={busy} onCopy={copy} />)}</div> : null}
            {running
              ? <md-filled-tonal-button disabled={busy} onClick={() => action('disconnect')}>Disconnect</md-filled-tonal-button>
              : <md-filled-button disabled={busy || !status || waiting} onClick={connectOrSignIn}>{signingIn ? 'Sign in' : 'Connect'}</md-filled-button>}
          </section>

          {running && <button className="summary" onClick={() => setPage('devices')}>
            <span className="summary-count"><i className="dot good" />{onlineCount}<span>of {total}</span></span>
            <span className="summary-label">{total === 1 ? 'device online' : 'devices online'}</span>
            <Icon d={icons.chevron} />
          </button>}

          {status?.Health?.length ? <ul className="health" aria-label="Warnings">{status.Health.map((message) => <li key={message}>{message}</li>)}</ul> : null}

          <dl className="details">
            {!stopped && <div className="setting">
              <dt>
                <span className="setting-label">Run as exit node</span>
                <small className="setting-hint">{exitNodeHint}</small>
              </dt>
              <dd>
                <md-switch
                  ref={exitSwitch}
                  selected={advertiseExitNode}
                  disabled={busy || !running || (usingExitNode && !advertiseExitNode)}
                  aria-label="Run as exit node"
                  onChange={toggleExitNode}
                />
              </dd>
            </div>}
            {!stopped && <div className="setting">
              <dt>
                <span className="setting-label">Tailscale SSH</span>
                <small className="setting-hint">{sshHint}</small>
              </dt>
              <dd>
                <md-switch
                  ref={sshSwitch}
                  selected={sshEnabled}
                  disabled={busy || !running}
                  aria-label="Tailscale SSH"
                  onChange={toggleSSH}
                />
              </dd>
            </div>}
            <div className="setting">
              <dt>
                <span className="setting-label">Keep awake</span>
                <small className="setting-hint">{keepAwake ? 'Holding a wakelock while running · uses more battery' : 'Prevent sleep for exit node, SSH, or Serve · uses more battery'}</small>
              </dt>
              <dd>
                <md-switch
                  ref={awakeSwitch}
                  selected={keepAwake}
                  disabled={busy || !status}
                  aria-label="Keep awake"
                  onChange={toggleKeepAwake}
                />
              </dd>
            </div>
            <div><dt>Version</dt><dd>{status?.Version?.split('-')[0] ?? '–'}</dd></div>
            <div><dt>Background service</dt><dd><md-text-button disabled={busy || !status} onClick={() => action(stopped ? 'start' : 'stop')}>{stopped ? 'Start' : 'Stop'}</md-text-button></dd></div>
          </dl>
        </>}

        {page === 'devices' && <section aria-label="Devices">
          <input className="search" type="search" aria-label="Search devices" value={query} onChange={(event) => setQuery(event.target.value)} placeholder="Search by name, system or address" />
          {!running && total > 0 && <p className="stale">Not connected. This list may be out of date.</p>}
          {selfMatches && selfPeer && <div className="group">
            <h3>This device</h3>
            <ul className="peers"><PeerRow peer={selfPeer} state={running ? 'Online' : title} busy={busy} open={openPeer === 'self'} onToggle={() => setOpenPeer(openPeer === 'self' ? '' : 'self')} onCopy={copy} /></ul>
          </div>}
          {peers.length
            ? <>{group('Online', onlinePeers)}{group('Offline', offlinePeers)}</>
            : (total > 0 || !selfMatches) && <div className="empty">
              <p>{total ? `Nothing matches “${query.trim()}”` : running ? 'No other devices yet' : 'Connect to see your devices'}</p>
              {!total && !running && status && <md-filled-button disabled={busy || waiting} onClick={() => { setPage('overview'); connectOrSignIn() }}>{signingIn ? 'Sign in' : 'Connect'}</md-filled-button>}
            </div>}
        </section>}

        {page === 'log' && <section aria-label="Log">
          <div className="log-actions"><md-text-button disabled={busy || !log} onClick={() => { if (log) copy(log, 'Log') }}>Copy log</md-text-button></div>
          <pre tabIndex={0} aria-label="Daemon log">{log === undefined ? 'Loading…' : log || 'No log yet'}</pre>
        </section>}
      </main>

      <dialog ref={renameDialog} aria-labelledby="rename-heading" onClose={() => setDraftName('')}>
        <h2 id="rename-heading">Rename device</h2>
        <p>Other devices use this name to reach your phone.</p>
        <input className="search" autoFocus aria-label="Device name" value={draftName} maxLength={63} onChange={(event) => setDraftName(event.target.value)} onKeyDown={(event) => { if (event.key === 'Enter') rename() }} />
        <div className="dialog-actions">
          <md-text-button onClick={() => renameDialog.current?.close()}>Cancel</md-text-button>
          <md-filled-tonal-button disabled={!draftName.trim()} onClick={rename}>Save</md-filled-tonal-button>
        </div>
      </dialog>

      <nav aria-label="Main navigation">{(['overview', 'devices', 'log'] as const).map((tab) => <button key={tab} aria-current={page === tab ? 'page' : undefined} onClick={() => setPage(tab)}>
        <span className="nav-icon"><Icon d={icons[tab]} />{tab === 'devices' && running && total > 0 && <b aria-label={`${onlineCount} online`}>{onlineCount}</b>}</span>
        {tab === 'overview' ? 'Overview' : tab === 'devices' ? 'Devices' : 'Log'}
      </button>)}</nav>
      <div className="notice" role="status" aria-live="polite">{notice}</div>
    </>
  )
}

createRoot(document.getElementById('root')!).render(<App />)
