import assert from 'node:assert/strict'
import { test } from 'node:test'
import { authURL, command, copyText, lastSeen, machineName, openLogin, parseBool, parsePrefs, parseStatus, shellQuote } from '../src/api.ts'

test('bridge errors, status parsing, and sign-in quoting', async () => {
  globalThis.window = globalThis
  assert.equal(shellQuote("a'b"), "'a'\\''b'")
  assert.throws(() => parseStatus('{}'), /invalid status/)
  assert.throws(() => parseStatus('null'), /invalid status/)
  assert.equal(parseStatus('{"BackendState":"Stopped","Peer":null,"Health":null}').BackendState, 'Stopped')
  assert.throws(() => parseStatus('{"BackendState":"Running","Peer":{"a":null}}'), /invalid status/)
  assert.throws(() => parseStatus('{"BackendState":"Running","Self":{"HostName":7}}'), /invalid status/)
  assert.throws(() => parseStatus('{"BackendState":"Running","Self":{"HostName":"phone","ExitNodeOption":"yes"}}'), /invalid status/)
  assert.equal(parseStatus('{"BackendState":"Running","Self":{"HostName":"phone","ExitNodeOption":true}}').Self?.ExitNodeOption, true)
  assert.equal(parseBool('true\n'), true)
  assert.equal(parseBool('false\n'), false)
  assert.throws(() => parseBool('maybe'), /invalid setting/)
  assert.deepEqual(parsePrefs('{"AdvertiseRoutes":["0.0.0.0/0"],"ExitNodeID":"n123","ExitNodeAllowLANAccess":true,"RouteAll":true,"ShieldsUp":true,"RunSSH":true}'), {
    advertiseExitNode: true,
    exitNodeConfigured: true,
    exitNodeAllowLan: true,
    acceptRoutes: true,
    shieldsUp: true,
    ssh: true,
  })
  assert.deepEqual(parsePrefs('{}'), {
    advertiseExitNode: false,
    exitNodeConfigured: false,
    exitNodeAllowLan: false,
    acceptRoutes: false,
    shieldsUp: false,
    ssh: false,
  })
  assert.throws(() => parseStatus('{"BackendState":"Running","Health":[{}]}'), /invalid status/)
  assert.throws(() => authURL('javascript:alert(1)'), /Invalid sign-in/)
  assert.throws(() => authURL('https://user:password@example.com/'), /Invalid sign-in/)
  await assert.rejects(command('status'), /Open this WebUI/)
  globalThis.ksu = { exec: () => { throw new Error('Bridge failed') } }
  await assert.rejects(command('status'), /Bridge failed/)
  globalThis.ksu.exec = (_, __, callback) => globalThis[callback](1, '', 'Daemon failed')
  await assert.rejects(command('start'), /Daemon failed/)
  let invoked = ''
  globalThis.ksu.exec = (cmd, _, callback) => {
    invoked = cmd
    globalThis[callback](0, '{"BackendState":"Running"}', '')
  }
  assert.equal(parseStatus(await command('status')).BackendState, 'Running')
  await command('advertise-exit-node', 'on')
  assert.ok(invoked.endsWith(" advertise-exit-node 'on'"))
  await command('ssh', 'on')
  assert.ok(invoked.endsWith(" ssh 'on'"))
  await command('keep-awake', 'on')
  assert.ok(invoked.endsWith(" keep-awake 'on'"))
  await command('exit-node', '100.64.0.8')
  assert.ok(invoked.endsWith(" exit-node '100.64.0.8'"))
  await openLogin("https://login.tailscale.com/a/test?name=a'b")
  assert.ok(invoked.endsWith(shellQuote(authURL("https://login.tailscale.com/a/test?name=a'b"))))
  delete globalThis.ksu
  delete globalThis.window
})

test('copy uses the WebView fallback when clipboard permission is denied', async () => {
  const originalNavigator = Object.getOwnPropertyDescriptor(globalThis, 'navigator')
  const originalDocument = globalThis.document
  const originalHTMLElement = globalThis.HTMLElement
  let selected = false
  let removed = false
  let focused = false
  let copied = ''
  globalThis.HTMLElement = class { focus() { focused = true } }
  const field = { value: '', style: {}, setAttribute() {}, select() { selected = true }, remove() { removed = true } }
  globalThis.document = {
    activeElement: new globalThis.HTMLElement(),
    createElement: () => field,
    body: { append() {} },
    execCommand: (name) => {
      assert.equal(name, 'copy')
      assert.ok(selected)
      copied = field.value
      return true
    },
  }
  Object.defineProperty(globalThis, 'navigator', { configurable: true, value: { clipboard: { writeText: async () => { throw new Error('Permission denied') } } } })
  try {
    await copyText('100.64.0.7')
    assert.equal(copied, '100.64.0.7')
    assert.ok(removed && focused)
    removed = focused = false
    globalThis.document.execCommand = () => false
    await assert.rejects(copyText('100.64.0.7'), /copy/i)
    assert.ok(removed && focused)
  } finally {
    Object.defineProperty(globalThis, 'navigator', originalNavigator)
    globalThis.document = originalDocument
    globalThis.HTMLElement = originalHTMLElement
  }
})

test('device names come from MagicDNS and last seen reads naturally', () => {
  assert.equal(machineName({ HostName: 'localhost', DNSName: 'localhost-0.tail.ts.net.' }), 'localhost-0')
  assert.equal(machineName({ HostName: 'DESKTOP-T4MJC0M' }), 'DESKTOP-T4MJC0M')
  const now = Date.parse('2026-11-28T12:00:00Z')
  assert.equal(lastSeen('0001-01-01T00:00:00Z', now), '')
  assert.equal(lastSeen(undefined, now), '')
  assert.equal(lastSeen('2026-11-28T11:59:40Z', now), 'just now')
  assert.equal(lastSeen('2026-11-28T11:15:00Z', now), '45 min ago')
  assert.equal(lastSeen('2026-11-28T07:00:00Z', now), '5 h ago')
  assert.equal(lastSeen('2026-11-27T10:00:00Z', now), 'yesterday')
  assert.equal(lastSeen('2026-11-23T12:51:15Z', now), '5 days ago')
  assert.match(lastSeen('2026-10-01T00:00:00Z', now), /2026/)
})
