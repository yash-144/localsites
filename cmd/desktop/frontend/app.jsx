import React, { useEffect, useState } from 'react'
import { createRoot } from 'react-dom/client'
import { Button, Tabs, TextField, Theme } from '@radix-ui/themes'
import { ArrowLeft, ArrowUpRight, Check, ChevronRight, Copy, Folder, FolderPlus, Layers2 } from 'lucide-react'
import '@radix-ui/themes/tokens.css'
import '@radix-ui/themes/components.css'
import pixelMark from '../../../internal/localsites/launchui/mark.html'
import '../../../internal/localsites/launchui/pixel.css'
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

function Startup({ error, leaving, onRetry, onFadeEnd }) {
  return <main
    className="launch-scene boot-screen"
    data-motion={error ? 'off' : 'on'}
    data-leaving={leaving}
    aria-hidden={leaving || undefined}
    onTransitionEnd={event => {
      if (leaving && event.target === event.currentTarget && event.propertyName === 'opacity') onFadeEnd()
    }}
  >
    <div dangerouslySetInnerHTML={{ __html: pixelMark }} />
    <div className="launch-copy">
      <h1>Local Sites</h1>
      <div className="launch-status" role={error ? 'alert' : 'status'}>
        <span className="launch-dots" aria-hidden="true"><i /><i /><i /></span>
        <p>{error || 'Getting your projects ready…'}</p>
      </div>
      {error && <Button size="2" color="gray" className="boot-retry" onClick={onRetry}>Try again</Button>}
    </div>
  </main>
}

function ProjectList({ projects, onChoose, onImport, available }) {
  return <section className="screen">
    <header className="screen-heading">
      <h1>Projects</h1>
      <Button onClick={onImport} disabled={!available}><FolderPlus size={16} />Import project</Button>
    </header>
    {projects.length === 0 && available && <div className="empty">
      <Folder size={26} strokeWidth={1.5} />
      <h2>No projects yet</h2>
      <p>Choose a local project folder to get started.</p>
    </div>}
    <nav className="project-list" aria-label="Projects">
      {projects.map(site => <button key={site.id} className="project-row" onClick={() => onChoose(site.id)}>
        <Folder size={19} strokeWidth={1.6} />
        <span className="project-name"><strong>{site.name}</strong><code>{displayAddress(site.address)}</code></span>
        <Status site={site} />
        <ChevronRight size={15} />
      </button>)}
    </nav>
  </section>
}

function ImportProject({ onBack, onImport }) {
  const [folder, setFolder] = useState('')
  const [name, setName] = useState('')
  const [command, setCommand] = useState('')
  const [url, setURL] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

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
    <Button variant="ghost" color="gray" onClick={onBack}><ArrowLeft size={16} />Projects</Button>
    <h1>Import project</h1>
    <form className="fields" onSubmit={submit}>
      <label>Project folder
        <div className="folder-picker">
          <TextField.Root placeholder="Choose a folder" value={folder} readOnly />
          <Button type="button" variant="outline" color="gray" onClick={choose}><Folder size={16} />Choose folder</Button>
        </div>
      </label>
      <label>Project name<TextField.Root value={name} placeholder="Use folder name" onChange={event => setName(event.target.value)} /></label>
      <label>Startup command<TextField.Root required value={command} placeholder="npm run dev" onChange={event => setCommand(event.target.value)} /></label>
      <label>Localhost URL<TextField.Root required type="url" value={url} placeholder="http://localhost:3000" onChange={event => setURL(event.target.value)} /></label>
      {error && <p className="error" role="alert">{error}</p>}
      <div><Button type="submit" disabled={!folder || busy}>Import project</Button></div>
    </form>
  </section>
}

function ProjectDetail({ site, onBack, onChange }) {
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
    <Button variant="ghost" color="gray" onClick={onBack}><ArrowLeft size={16} />Projects</Button>
    <header className="screen-heading">
      <div>
        <h1>{site.name}</h1>
        <div className="address-line">
          <code className="address">{displayAddress(site.address)}</code>
          <Button variant="ghost" color="gray" size="1" onClick={copyAddress} aria-label={copied ? 'Address copied' : 'Copy address'}>
            {copied ? <Check size={14} /> : <Copy size={14} />}
          </Button>
        </div>
      </div>
      <Button disabled={working || site.state === 'missing'} onClick={() => action('OpenSite')}>Open site <ArrowUpRight size={15} /></Button>
    </header>
    <div className="actions">
      <Status site={site} />
      <Button variant="ghost" color="gray" disabled={working || site.state === 'running' || site.state === 'missing'} onClick={() => action('Start')}>Start</Button>
      <Button variant="ghost" color="gray" disabled={busy || site.state === 'stopped' || site.state === 'stopping' || site.state === 'missing'} onClick={() => action('Stop')}>Stop</Button>
    </div>
    <Tabs.Root value={tab} onValueChange={changeTab}>
      <Tabs.List aria-label="Project details"><Tabs.Trigger value="overview">Overview</Tabs.Trigger><Tabs.Trigger value="logs">Logs</Tabs.Trigger></Tabs.List>
      {error && <p className="error" role="alert">{error}</p>}
      <Tabs.Content value="overview" className="tab-page">
        {!error && site.message && <p className="error" role="status">{site.message}</p>}
        <h2>Project settings</h2>
        <dl><dt>Folder</dt><dd>{site.folder}</dd><dt>Startup command</dt><dd><code>{site.command}</code></dd><dt>Localhost URL</dt><dd><code>{site.url}</code></dd></dl>
      </Tabs.Content>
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
  const [boot, setBoot] = useState('starting')
  const [bootError, setBootError] = useState('')
  const [attempt, setAttempt] = useState(0)
  const site = projects.find(project => project.id === id)

  useEffect(() => {
    let active = true
    let timer
    const started = performance.now()
    async function connect() {
      try {
        const list = await launcher().Connect()
        if (!active) return
        const reducedMotion = window.matchMedia('(prefers-reduced-motion: reduce)').matches
        const remaining = reducedMotion ? 0 : Math.max(0, 260 - (performance.now() - started))
        timer = setTimeout(() => {
          setProjects(list || [])
          setConnection('')
          setBoot(reducedMotion ? 'ready' : 'revealing')
        }, remaining)
      } catch (failure) {
        if (active) {
          setBootError(String(failure))
          setBoot('error')
        }
      }
    }
    connect()
    return () => { active = false; clearTimeout(timer) }
  }, [attempt])

  useEffect(() => {
    if (boot !== 'revealing') return
    const preference = window.matchMedia('(prefers-reduced-motion: reduce)')
    function respectMotion() {
      if (preference.matches) setBoot('ready')
    }
    respectMotion()
    preference.addEventListener('change', respectMotion)
    return () => preference.removeEventListener('change', respectMotion)
  }, [boot])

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
    setBootError('')
    setBoot('starting')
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

  const showDesktop = boot === 'revealing' || boot === 'ready'
  return <Theme appearance="light" accentColor="indigo" grayColor="slate">
    {showDesktop && <div className="desktop-shell">
      <header className="titlebar"><span className="mark"><Layers2 size={17} /></span>Local Sites</header>
      <main className="desktop-content">
        {connection && <div className="connection" role="status"><span>{connection}</span><Button variant="soft" color="gray" size="1" onClick={retry}>Reconnect</Button></div>}
        {screen === 'projects' && <ProjectList projects={projects} onChoose={choose} onImport={() => setScreen('import')} available={!connection} />}
        {screen === 'import' && <ImportProject onBack={() => setScreen('projects')} onImport={next => { applySite(next); choose(next.id) }} />}
        {screen === 'detail' && site && <ProjectDetail key={id} site={site} onBack={() => setScreen('projects')} onChange={applySite} />}
      </main>
      <footer className="desktop-status"><span className="status"><i data-state={connection ? 'stopped' : 'running'} />{connection ? 'Local addresses unavailable' : 'Local addresses on'}</span></footer>
    </div>}
    {boot !== 'ready' && <Startup error={bootError} leaving={boot === 'revealing'} onRetry={retry} onFadeEnd={() => setBoot('ready')} />}
  </Theme>
}

createRoot(document.getElementById('root')).render(<App />)
