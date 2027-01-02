import { chromium } from 'playwright-core'

const agents = {
  windows: 'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/142.0.0.0 Safari/537.36 Edg/142.0.0.0',
  mac: 'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) wails.io',
}

// Exercise the built assets offline. Replace the Wails binding and native window calls.
export async function desktop(t, platform = 'linux', extra = {}) {
  const browser = await chromium.launch({ executablePath: process.env.CHROMIUM || '/usr/bin/chromium' })
  t.after(() => browser.close())
  const page = await browser.newPage({ colorScheme: 'dark', viewport: { width: 1024, height: 680 }, ...agents[platform] && { userAgent: agents[platform] } })
  page.setDefaultTimeout(4000)
  const errors = []
  page.on('pageerror', e => errors.push(e.message))
  page.on('console', m => { if (m.type() === 'error') errors.push(m.text()) })
  await page.route('**/*', route => {
    const url = new URL(route.request().url())
    if (url.origin !== 'https://desktop.invalid') return route.abort()
    return route.fulfill({ path: 'dist' + (url.pathname === '/' ? '/index.html' : url.pathname) })
  })

  const view = {
    stale: false, target: { kind: 'linux', distribution: '', user: 'local', uid: 1000, name: '', address: '', port: 0, fingerprint: '' }, targetError: null,
    version: 'v0.1.0', machineError: '', hostError: '',
    projects: { list: [], issues: [] }, projectError: '',
    inventoryError: '',
    inventory: {
      host: 'workstation', user: 'local',
      summary: ['Machines','Images','Guest Kernels','Vaults','Disks','Policies','Routes','Host Access','Forwards','GPUs','Peers']
        .map(resource => ({ resource, complete: true, scope: 'Host', problem: '' })),
      routes: [
        { from: 'dev', to: 'web', port: 443, status: 'Waiting', note: 'web is not running' },
        { from: 'web', to: 'dev', port: 8080, status: 'Blocked', note: 'No matching listen rule' },
      ],
      host_access: [{ vm: 'dev', kind: 'Host port', target: '8080', open: true }],
      forwards: [{ ref: 'forward-1', vm: 'dev', port: '8080', state: 'active/running', listen: '127.0.0.1:8080', needs_key: true }],
      images: [{ ref: 'image-1', keep: 'These machines use this image: Development, Research, Web Server. Remove them first.', name: 'debian', tier: 'native', release: 2, error: '', owner: 'dev', stored_bytes: 300 * 1048576 }],
      kernels: [{ kind: 'cpu', version: '6.12', release: 2, error: '' }],
      vaults: [{ ref: 'vault-1', keep: 'This vault is attached to a running machine. Stop the machine first.', name: 'dev', mib: 8192, mode: 'sealed', busy: false, in_use: true, owner_uid: 1000, error: '' }],
      disks: [],
      policies: [{ ref: 'file-1', name: 'sandbox', file: 'sandbox.json', valid: false, problems: ['Missing image'] }, { ref: 'file-2', name: 'web', file: 'web.json', valid: true, problems: null }],
      gpus: [], peers: [],
    },
    upgradeError: '',
    upgrades: { outdated: 0, items: [
      { component: 'programs', name: 'Router', state: 'current', installed: 'v0.1.0', available: 'v0.1.0', reason: '', action: 'none', waits_for: null, needs_restart: false, command: '', note: '' },
      { component: 'kernel', name: 'cpu', state: 'current', installed: '6.12-scuro-cpu', available: '', reason: '', action: 'none', waits_for: null, needs_restart: false, command: '', note: '' },
    ] },
    machines: [
      { ref: 'dev-1', actions: ['logs', 'terminal', 'boot', 'copy', 'stop', 'restart', 'pause', 'edit', 'save', 'label'], name: 'dev', label: 'Development', image: 'Debian', state: 'running', spec: { vcpus: 4, memory_mib: 8192, vault_mib: 16384, scratch_mib: 1024, routes: 1, egress: 4 },
        stats: { cpu_percent: -1, mem_used_mib: 2100, mem_total_mib: 8192 },
        kernel: '6.12', health: 'ok', host_ports: [22, 8080], channel: 'secure', tpm: 'measured' },
      { ref: 'research-1', actions: ['resume', 'stop'], name: 'research', label: 'Research', image: 'Debian', state: 'paused', spec: { vcpus: 2, memory_mib: 4096 } },
      { ref: 'web-0', actions: ['start', 'edit', 'save', 'label', 'remove'], name: 'web', label: 'Web Server', image: 'Debian', state: 'stopped', spec: null },
    ],
    doctor: {
      os: 'Linux', kernel: '6.12', ok: false, findings: [
        { level: 'ok', group: 'required', message: 'KVM is available' },
        { level: 'error', group: 'required', message: 'Service unavailable', hint: 'Check the service' },
      ],
    },
  }
  await page.addInitScript(({ first, platform }) => {
    window.actions = []
    let maximized = false
    window.runtime = {
      Environment: async () => ({ platform }),
      WindowIsMaximised: async () => maximized,
      WindowMinimise: () => window.actions.push('minimize'),
      WindowToggleMaximise: () => {
        maximized = !maximized
        window.actions.push(maximized ? 'maximize' : 'restore')
        window.dispatchEvent(new Event('resize'))
      },
      Quit: () => window.actions.push('quit'),
      EventsOn: (name, run) => { window.events = { ...window.events, [name]: run }; return () => {} },
      ClipboardSetText: async text => { window.actions.push('copy ' + text); return true },
      ClipboardGetText: async () => window.clip ?? '',
    }
    window.reply = first
    window.details = {
      error: null, live: true, next_start: 'different', saved_changes: ['+ egress to example.com:443'], disk: '', gpu_mode: 'none', volumes: null,
      egress: ['<b>deb.debian.org</b> 443 [read-only]'], routes: null, listen: ['22 from host', '8080 from host'], host_exec: false, budget: null, budget_resets: '',
      secure_channel: 'required', end_to_end: 'default', scratch_encryption: 'required', vault_seal: 'off', boot_tpm: 'required', rollback: 'required',
      denied: [{ at: 1700000000, kind: 'connect', dest: 'example.com:443', reason: 'No rule' }],
      copy: 'ssh',
    }
    window.network = {
      error: null, missing: '', since: 1700000000, epoch: 'e', seq: 9, dropped: 0, events: [{ text: 'Too many new connections', count: 2 }],
      rows: [
        { site: 'files', seq: 9, read: true, full: false, block: false, dest: 'files.example.org:443', result: 'No rule for this destination', note: '', tone: 'warning', request: false, count: 2, last: 1700000100 },
        { site: 'api-b', seq: 8, read: false, full: false, block: true, dest: '<b>api.example.com</b>:443', result: 'Allowed', note: '', tone: 'ok', request: false, count: 1200, last: 1700000090 },
        { site: 'api', seq: 7, read: false, full: true, block: false, dest: 'api.example.com:443', result: 'Method not allowed', note: 'Read-only access does not allow this request.', tone: 'warning', request: true, count: 1, last: 1700000080 },
      ],
    }
    window.all = { missing: 'This version of Scuro does not record network activity.', machines: [] }
    window.recipe = {
      error: '', cancelled: false, ref: 'recipe-1', file: '', valid: true, problems: [], name: 'debian', image: 'debian', host_ssh: true,
      images: [{ name: 'debian', needs_vault: true, needs_scratch: true, needs_login: true, needs_sources: ['deb.debian.org', 'snapshot.debian.org'] }, { name: 'web' }], gpus: [],
      vcpus: 2, memory_mib: 2048, scratch_mib: 128, vault_mib: 6144, gpu_mode: 'none', volumes: [], egress: ['deb.debian.org port 443 (read-only)', 'snapshot.debian.org port 443 (read-only)'],
      routes: [], listen: ['Port 22 from this host'], local_ports: [], host_exec: false, credentials: [], limits: [], image_rules: [], required: ['Boot TPM'], turned_off: [], unlisted: [],
    }
    window.calls = []
    // Live View and its terminal answer each request with the next change, and wait for more.
    window.lives = []
    window.screens = []
    window.input = [] // what the terminal got
    const adds = list => (...parts) => {
      window[list].push(...parts)
      window.dispatchEvent(new Event(list))
    }
    window.send = adds('lives')
    window.draw = adds('screens')
    const nexts = (list, same) => async (_, cursor) => {
      const at = Number(cursor || 0)
      while (!window[list][at]) await new Promise(next => window.addEventListener(list, next, { once: true }))
      return { error: null, cursor: String(at + 1), ...same, ...window[list][at] }
    }
    let terminals = 0
    // A test can replace an answer, or hold it with a promise.
    window.answers = {
      Overview: () => structuredClone(window.reply),
      About: () => ({ version: 'v0.1.0', revision: '0123456789ab' }),
      MachineDetails: () => window.details,
      NetworkActivity: () => window.network,
      Live: nexts('lives', { state: 'live', reason: '', at: 1700000100, again: false, vm: null, use: null, network: null, budget: null, controls: null, log: null, log_problem: '' }),
      EndLive: () => {},
      StartTerminal: () => ({ id: 't-' + ++terminals, error: '', command: '', rebuild: '', restart: false }),
      Terminal: nexts('screens', { state: 'open', message: '', cols: 80, rows: 24, lines: [], at: { row: 0, col: 0, visible: true }, history: 0, back: 0, full_screen: false }),
      TypeInTerminal: (_, input) => { window.input.push(...input); return '' },
      EndTerminal: () => {},
      BlockNetwork: () => ({ status: 'done', message: '', name: 'dev', comparison: null }),
      AllNetworkActivity: () => window.all,
      CheckSSH: () => ({ ready: true, ended: false, detail: '' }),
      CheckPeer: () => ({ ok: true, message: 'lab answered with the key that this host trusts.' }),
      OpenTerminal: () => ({ error: '', command: '' }),
      OpenShell: () => ({ error: '', command: '', rebuild: '', restart: false }),
      Waking: () => true,
      OpenConsole: () => ({ error: '', command: '' }),
      OpenLogs: () => ({ error: '', command: '' }),
      CheckPort: () => ({ ok: true, message: 'A program in the machine accepted the connection.' }),
      CheckBoot: () => ({ ok: true, message: 'Scuro verified the TPM record.' }),
      OpenDashboard: () => ({ error: '', command: '' }),
      OpenUpgrade: () => ({ error: '', command: '' }),
      BuildRecipes: () => ({ error: '', can_build: true, can_trust: true, can_save: true, can_arm: true, recipes: [
        { name: 'workbench', description: 'Debian workspace with Python, Git and command-line tools' },
      ] }),
      OpenSpecFile: () => ({ error: '', cancelled: true, ref: '', file: '' }),
      PreviewBuild: () => ({ error: 'Not configured', token: '' }),
      OpenKeySetup: () => ({ error: '', command: '' }),
      OpenBuild: () => ({ error: '', command: '' }),
      PreviewRebuild: () => ({ error: 'Not configured', token: '' }),
      OpenRebuild: () => ({ error: '', command: '' }),
      ReadRecipe: () => window.recipe,
      Targets: () => ({ here: platform === 'linux', wsl: platform === 'windows', choices: platform === 'windows' ? ['Ubuntu', 'Test Distribution'] : [], saved: true, error: '', hosts: [], hosts_error: '' }),
    }
    const Desktop = new Proxy({}, {
      get: (_, name) => async (...args) => {
        if (!['Overview', 'About', 'AllNetworkActivity', 'Live', 'Terminal'].includes(name)) window.calls.push([name, ...args].join(' '))
        return window.answers[name](...args)
      },
    })
    window.go = { main: { Desktop } }
  }, { first: { ...view, ...extra }, platform })
  await page.goto('https://desktop.invalid')
  await page.getByText('8 GiB').waitFor()
  return { page, errors }
}

export const ubuntu = { target: { kind: 'wsl', distribution: 'Ubuntu', user: 'dev', uid: 1000, name: '', address: '', port: 0, fingerprint: '' } }

// Tells if the user can see all of an element: it is inside its window, and
// nothing is in front of it.
export const inView = target => target.evaluate(el => {
  const box = el.getBoundingClientRect(), all = (el.closest('dialog') ?? document.body).getBoundingClientRect()
  const front = document.elementFromPoint(box.left + box.width / 2, box.top + box.height / 2)
  return box.top >= all.top && box.bottom <= all.bottom && el.contains(front)
})
