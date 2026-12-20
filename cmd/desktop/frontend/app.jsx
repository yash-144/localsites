import React, { useEffect, useState } from 'react'
import { createRoot } from 'react-dom/client'
import { Button, DropdownMenu, IconButton, Popover, Tabs, TextField, Theme, Tooltip } from '@radix-ui/themes'
import { ArrowLeft, ArrowUpRight, Check, ChevronRight, Copy, Folder, FolderPlus, Globe, MoreHorizontal, Search } from 'lucide-react'
import '@radix-ui/themes/tokens.css'
import '@radix-ui/themes/components.css'
import './app.css'

const launcher = () => window.go.main.App
const labels = { running: 'Running', starting: 'Starting', stopped: 'Stopped', stopping: 'Stopping', failed: 'Couldn’t start', missing: 'Folder missing' }
const displayAddress = address => address.replace('http://', '')

function lastRan(timestamp) {
  if (!timestamp) return 'Never ran'
  const minutes = Math.max(0, Math.floor((Date.now() - timestamp) / 60000))
  if (minutes === 0) return 'Last ran just now'
  const [count, unit] = minutes < 60 ? [minutes, 'minute'] : minutes < 1440 ? [Math.floor(minutes / 60), 'hour'] : [Math.floor(minutes / 1440), 'day']
  return 'Last ran ' + count + ' ' + unit + (count === 1 ? '' : 's') + ' ago'
}

function Status({ site }) {
  return <span className="status"><i data-state={site.state} />{site.state === 'stopped' ? lastRan(site.lastRun) : labels[site.state]}</span>
}

function ProjectList({ projects, onChoose, onImport, available, connecting }) {
  const [search, setSearch] = useState('')
  const query = search.trim().toLowerCase()
  const visible = projects.filter(site => !query || site.name.toLowerCase().includes(query) || site.address.includes(query))
  return <section className="screen">
    <header className="screen-heading list-heading">
      <h1>Projects</h1>
      <div className="heading-actions">
        {projects.length > 0 && <Popover.Root>
          <Tooltip content="Search projects">
            <Popover.Trigger><IconButton variant="ghost" color="gray" aria-label="Search projects"><Search size={17} /></IconButton></Popover.Trigger>
          </Tooltip>
          <Popover.Content align="end" width="230px">
            <TextField.Root type="search" value={search} onChange={event => setSearch(event.target.value)} placeholder="Search projects" aria-label="Search projects">
              <TextField.Slot><Search size={15} /></TextField.Slot>
            </TextField.Root>
            {search && <Button variant="ghost" color="gray" className="clear-search" onClick={() => setSearch('')}>Clear search</Button>}
          </Popover.Content>
        </Popover.Root>}
        <Button onClick={onImport} disabled={!available}><FolderPlus size={16} />Import project</Button>
      </div>
    </header>
    {connecting && <p className="connecting" role="status">Connecting to Local Sites…</p>}
    {projects.length === 0 && available && <div className="empty">
      <Folder size={26} strokeWidth={1.5} />
      <h2>No projects yet</h2>
      <p>Choose a local project folder to get started.</p>
    </div>}
    {visible.length > 0 && <nav className="project-list" aria-label="Projects">
      <div className="project-columns" aria-hidden="true"><span>Project</span><span>Local address</span><span>Status</span></div>
      {visible.map(site => <button key={site.id} className="project-row" onClick={() => onChoose(site.id)}>
        <span className="project-name"><Folder size={17} strokeWidth={1.6} /><strong>{site.name}</strong></span>
        <code>{displayAddress(site.address)}</code>
        <Status site={site} />
        <ChevronRight size={15} />
      </button>)}
    </nav>}
    {projects.length > 0 && visible.length === 0 && <p className="connecting" role="status">No matching projects.</p>}
  </section>
}

function previewAddress(pattern, name, folder, projects) {
  if (!pattern || (!name.trim() && !folder)) return ''
  const projectName = name.trim() || folder.split(/[\/]/).filter(Boolean).at(-1) || ''
  const base = projectName.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '') || 'project'
  let slug = base
  let candidate = projectName
  for (let suffix = 2; projects.some(site => site.slug === slug || site.name.toLowerCase() === candidate.toLowerCase()); suffix++) {
    slug = base + '-' + suffix
    candidate = projectName + '-' + suffix
  }
  return displayAddress(pattern.replace('{project}', slug))
}

function FolderField({ id, folder, onChoose, disabled }) {
  return <div className="field">
    <label htmlFor={id}>Project folder</label>
    <div className="folder-picker">
      <TextField.Root id={id} className="mono-field" placeholder="Choose a folder" value={folder} readOnly />
      <Button type="button" variant="outline" color="gray" onClick={onChoose} disabled={disabled}><Folder size={16} />Choose folder</Button>
    </div>
  </div>
}

function ImportProject({ onBack, onImport, addressPattern, projects }) {
  const [folder, setFolder] = useState('')
  const [name, setName] = useState('')
  const [command, setCommand] = useState('')
  const [url, setURL] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const address = previewAddress(addressPattern, name, folder, projects)

  async function choose() {
    try {
      const result = await launcher().ChooseFolder()
      if (result) setFolder(result)
    } catch (failure) {
      setError(String(failure))
    }
  }

  async function submit(event) {
    event.preventDefault()
    setBusy(true)
    setError('')
    try {
      const site = await launcher().ImportProject({ name, folder, command, url })
      onImport(site)
    } catch (failure) {
      setError(String(failure))
      setBusy(false)
    }
  }

  return <section className="screen">
    <Button className="back-link" variant="ghost" color="gray" onClick={onBack}><ArrowLeft size={16} />Projects</Button>
    <header className="screen-heading"><h1>Import project</h1></header>
    <form className="fields" onSubmit={submit}>
      <FolderField id="import-folder" folder={folder} onChoose={choose} disabled={busy} />
      <div className="field-pair">
        <label>Project name<TextField.Root value={name} placeholder="Use folder name" onChange={event => setName(event.target.value)} /></label>
        <label>Local address<TextField.Root className="mono-field address-preview" value={address} placeholder="Assigned on import" readOnly /></label>
      </div>
      <label>Startup command<TextField.Root className="mono-field" required value={command} placeholder="npm run dev" onChange={event => setCommand(event.target.value)} /></label>
      <label>Localhost URL<TextField.Root className="mono-field" required type="url" value={url} placeholder="http://localhost:3000" onChange={event => setURL(event.target.value)} /></label>
      {error && <p className="error" role="alert">{error}</p>}
      <div className="form-actions">
        <Button type="button" variant="outline" color="gray" onClick={onBack} disabled={busy}>Cancel</Button>
        <Button type="submit" disabled={!folder || busy}>Import project</Button>
      </div>
    </form>
  </section>
}

function StartupSettings({ site, onChange, canEdit }) {
  const [folder, setFolder] = useState(site.folder)
  const [command, setCommand] = useState(site.command)
  const [url, setURL] = useState(site.url)
  const [busy, setBusy] = useState(false)
  const [message, setMessage] = useState('')
  const [error, setError] = useState('')
  const active = ['running', 'starting', 'stopping'].includes(site.state)
  const locked = active || !canEdit
  const dirty = folder !== site.folder || command !== site.command || url !== site.url

  async function choose() {
    try {
      const path = await launcher().ChooseFolder()
      if (path) {
        setFolder(path)
        setMessage('')
      }
    } catch (failure) {
      setError(String(failure))
    }
  }

  async function save(event) {
    event.preventDefault()
    setBusy(true)
    setError('')
    setMessage('')
    try {
      const updated = await launcher().UpdateStartup(site.id, { folder, command, url })
      setFolder(updated.folder)
      setCommand(updated.command)
      setURL(updated.url)
      onChange(updated)
      setMessage('Settings saved.')
    } catch (failure) {
      setError(String(failure))
    } finally {
      setBusy(false)
    }
  }

  return <form className="fields startup-fields" onSubmit={save}>
    {canEdit === false ? <p className="screen-hint">Restart the Local Sites launcher, then reopen the app to edit startup settings.</p>
      : active && <p className="screen-hint">Stop the project to change its startup settings.</p>}
    <FolderField id="startup-folder" folder={folder} onChoose={choose} disabled={locked || busy} />
    <label>Startup command<TextField.Root className="mono-field" required value={command} readOnly={locked} onChange={event => { setCommand(event.target.value); setMessage('') }} /></label>
    <label>Localhost URL<TextField.Root className="mono-field" required type="url" value={url} readOnly={locked} onChange={event => { setURL(event.target.value); setMessage('') }} /></label>
    {error && <p className="error" role="alert">{error}</p>}
    <div className="form-actions">
      <Button type="submit" disabled={!dirty || locked || busy}>Save settings</Button>
      {message && <span className="screen-hint" role="status">{message}</span>}
    </div>
  </form>
}

function ProjectDetail({ site, onBack, onChange, canEdit }) {
  const [tab, setTab] = useState('overview')
  const [logs, setLogs] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const [copied, setCopied] = useState(false)
  const working = busy || site.state === 'starting' || site.state === 'stopping'

  useEffect(() => {
    if (!copied) return
    const timer = setTimeout(() => setCopied(false), 1300)
    return () => clearTimeout(timer)
  }, [copied])

  async function action(method) {
    setBusy(true)
    setError('')
    try {
      const result = await launcher()[method](site.id)
      if (result) onChange(result)
    } catch (failure) {
      setError(String(failure))
    } finally {
      setBusy(false)
    }
  }

  async function changeTab(next) {
    setTab(next)
    if (next !== 'logs') return
    setError('')
    try {
      setLogs(await launcher().Logs(site.id))
    } catch (failure) {
      setError(String(failure))
    }
  }

  async function copyAddress() {
    try {
      await launcher().CopyAddress(site.address)
      setCopied(true)
    } catch {
      setError('Couldn’t copy the address.')
    }
  }

  return <section className="screen">
    <Button className="back-link" variant="ghost" color="gray" onClick={onBack}><ArrowLeft size={16} />Projects</Button>
    <header className="screen-heading detail-heading">
      <div>
        <h1>{site.name}</h1>
        <div className="address-line">
          <code className="address">{displayAddress(site.address)}</code>
          <Tooltip content={copied ? 'Copied' : 'Copy address'}>
            <IconButton variant="ghost" color="gray" size="1" onClick={copyAddress} aria-label={copied ? 'Address copied' : 'Copy address'}>
              {copied ? <Check size={14} /> : <Copy size={14} />}
            </IconButton>
          </Tooltip>
        </div>
        <div className="detail-status"><Status site={site} /></div>
      </div>
      <div className="heading-actions">
        <DropdownMenu.Root>
          <DropdownMenu.Trigger><IconButton color="gray" variant="outline" aria-label="Project actions"><MoreHorizontal size={17} /></IconButton></DropdownMenu.Trigger>
          <DropdownMenu.Content align="end">
            <DropdownMenu.Item disabled={working || site.state === 'running' || site.state === 'missing'} onSelect={() => action('Start')}>Start project</DropdownMenu.Item>
            <DropdownMenu.Item disabled={busy || ['stopped', 'stopping', 'missing'].includes(site.state)} onSelect={() => action('Stop')}>Stop project</DropdownMenu.Item>
            <DropdownMenu.Separator />
            <DropdownMenu.Item onSelect={() => changeTab('startup')}>Startup settings</DropdownMenu.Item>
          </DropdownMenu.Content>
        </DropdownMenu.Root>
        {site.state === 'missing'
          ? <Button onClick={() => changeTab('startup')}><Folder size={16} />Locate folder</Button>
          : <Button disabled={working} onClick={() => action('OpenSite')}>Open site <ArrowUpRight size={15} /></Button>}
      </div>
    </header>
    <Tabs.Root value={tab} onValueChange={changeTab}>
      <Tabs.List aria-label="Project details"><Tabs.Trigger value="overview">Overview</Tabs.Trigger><Tabs.Trigger value="logs">Logs</Tabs.Trigger><Tabs.Trigger value="startup">Startup settings</Tabs.Trigger></Tabs.List>
      {error && <p className="error" role="alert">{error}</p>}
      <Tabs.Content value="overview" className="tab-page">
        {!error && site.message && <p className="error" role="status">{site.message}</p>}
        <section className="detail-section">
          <h2>Services</h2>
          <div className="service-row"><span><Globe size={17} strokeWidth={1.6} />Web app</span><span className="status"><i data-state={site.state} />{labels[site.state]}</span></div>
        </section>
        <section className="detail-section activity">
          <h2>Recent activity</h2>
          {site.lastRun ? <div className="activity-row"><span>Startup requested</span><time dateTime={new Date(site.lastRun).toISOString()}>{lastRan(site.lastRun)}</time></div> : <p className="screen-hint">No runs yet.</p>}
        </section>
      </Tabs.Content>
      <Tabs.Content value="startup" className="tab-page"><StartupSettings site={site} onChange={onChange} canEdit={canEdit} /></Tabs.Content>
      <Tabs.Content value="logs" className="tab-page">
        <Button variant="ghost" color="gray" onClick={() => changeTab('logs')}>Refresh logs</Button>
        <pre>{logs || 'No logs yet.'}</pre>
      </Tabs.Content>
    </Tabs.Root>
  </section>
}

function App() {
  const [projects, setProjects] = useState([])
  const [screen, setScreen] = useState('projects')
  const [id, setID] = useState(null)
  const [connection, setConnection] = useState('')
  const [addressPattern, setAddressPattern] = useState('')
  const [canEditStartup, setCanEditStartup] = useState(null)
  const [boot, setBoot] = useState('starting')
  const [attempt, setAttempt] = useState(0)
  const site = projects.find(project => project.id === id)

  useEffect(() => {
    let active = true
    async function connect() {
      try {
        const list = await launcher().Connect()
        if (!active) return
        setProjects(list || [])
        setConnection('')
        setBoot('ready')
        try {
          const pattern = await launcher().AddressPattern()
          if (active) {
            setAddressPattern(pattern)
            setCanEditStartup(true)
          }
        } catch {
          const first = list?.[0]
          if (active) {
            setAddressPattern(first ? first.address.replace('//' + first.slug + '.', '//{project}.') : '')
            setCanEditStartup(false)
          }
        }
      } catch (failure) {
        if (active) {
          setConnection(String(failure))
          setBoot('error')
        }
      }
    }
    connect()
    return () => { active = false }
  }, [attempt])

  useEffect(() => {
    if (boot !== 'ready') return
    let active = true
    let timer
    async function refresh() {
      try {
        const list = await launcher().Projects()
        if (active) {
          setProjects(list || [])
          setConnection('')
        }
      } catch {
        if (active) setConnection('The Local Sites launcher is unavailable.')
      }
      if (active) timer = setTimeout(refresh, 1000)
    }
    timer = setTimeout(refresh, 1000)
    return () => { active = false; clearTimeout(timer) }
  }, [boot])

  function retry() {
    setConnection('')
    setBoot('starting')
    setCanEditStartup(null)
    setAttempt(current => current + 1)
  }

  function choose(projectID) {
    setID(projectID)
    setScreen('detail')
  }

  function applySite(next) {
    setProjects(current => current.some(item => item.id === next.id)
      ? current.map(item => item.id === next.id ? next : item)
      : [...current, next])
  }

  const available = boot === 'ready' && !connection
  const connecting = boot === 'starting'
  return <Theme appearance="dark" accentColor="indigo" grayColor="slate">
    <div className="desktop-shell">
      <div className="window-drag" aria-hidden="true" />
      <main className="desktop-content">
        {connection && <div className="connection" role="status"><span>{connection}</span><Button variant="soft" color="gray" size="1" onClick={retry}>Reconnect</Button></div>}
        {screen === 'projects' && <ProjectList projects={projects} onChoose={choose} onImport={() => setScreen('import')} available={available} connecting={connecting} />}
        {screen === 'import' && <ImportProject addressPattern={addressPattern} projects={projects} onBack={() => setScreen('projects')} onImport={next => { applySite(next); choose(next.id) }} />}
        {screen === 'detail' && site && <ProjectDetail key={id} site={site} onBack={() => setScreen('projects')} onChange={applySite} canEdit={canEditStartup} />}
      </main>
      <footer className="desktop-status"><span className="status"><i data-state={available ? 'running' : 'stopped'} />{connecting ? 'Connecting…' : available ? 'Local addresses on' : 'Local addresses unavailable'}</span></footer>
    </div>
  </Theme>
}

createRoot(document.getElementById('root')).render(<App />)
