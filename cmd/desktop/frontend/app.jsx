import React, { useCallback, useEffect, useLayoutEffect, useRef, useState } from 'react'
import { createRoot } from 'react-dom/client'
import { flushSync } from 'react-dom'
import './app.css'

const launcher = () => window.go.main.App

/* ---------- words ---------- */
const text = failure => String(failure?.message || failure)
const isMissing = site => site.state === 'missing' || (site.state === 'failed' && /folder could not be found/.test(site.message))
const isOn = site => ['running', 'starting', 'stopping'].includes(site.state)
const isBad = site => ['failed', 'missing'].includes(site.state)
// The port is plumbing. Copying and opening still use the full address.
const shown = address => address.replace(/^http:\/\//, '').replace(/:\d+$/, '')
const slugify = value => value.toLowerCase().replace(/[^a-z0-9]+/g, '-')
const tidy = folder => folder.replace(/^\/Users\/[^/]+(?=\/|$)/, '~')
const baseName = folder => folder.split(/[\/\\]/).filter(Boolean).at(-1) || ''
const hostAndPort = address => address.replace(/^http:\/\//, '')
const sameFolder = (a, b, mac) => mac ? a === b : a.toLowerCase() === b.toLowerCase()

function span(since) {
  const minutes = Math.floor((Date.now() - since) / 60000)
  if (minutes < 1) return ''
  const [count, unit] = minutes < 60 ? [minutes, 'minute'] : minutes < 1440 ? [Math.floor(minutes / 60), 'hour'] : [Math.floor(minutes / 1440), 'day']
  return `${count} ${unit}${count === 1 ? '' : 's'}`
}

function says(site) {
  const time = span(site.lastRun)
  if (isMissing(site)) return 'Folder not found'
  if (site.external) return 'Running externally'
  if (site.state === 'running') return time ? `Running for ${time}` : 'Just started'
  if (site.state === 'starting') return 'Starting'
  if (site.state === 'stopping') return 'Stopping'
  if (site.state === 'failed') return (site.message || 'Couldn’t start').split('. ')[0].replace(/\.$/, '')
  if (!site.lastRun) return 'Not started yet'
  return time ? `Last ran ${time} ago` : 'Last ran just now'
}

/* ---------- moving between screens ----------
   The address you picked travels, the field resizes and the rest fades. */
const still = matchMedia('(prefers-reduced-motion: reduce)')

function nameMovers() {
  document.querySelectorAll('[data-move]').forEach(element => {
    const box = element.getBoundingClientRect()
    element.style.viewTransitionName = box.bottom > 0 && box.top < innerHeight ? element.dataset.move : 'none'
  })
}

function move(update) {
  if (!document.startViewTransition || still.matches || document.hidden) return flushSync(update)
  nameMovers()
  const transition = document.startViewTransition(() => {
    flushSync(update)
    nameMovers()
  })
  transition.ready.catch(() => {})
  transition.finished.catch(() => {}).then(() => document.querySelectorAll('[data-move]').forEach(element => { element.style.viewTransitionName = '' }))
}

/* ---------- pieces ---------- */
const shapes = {
  find: <><circle cx="7" cy="7" r="4.5" /><path d="m10.500 10.500 3 3" /></>,
  settings: <><path d="M2 5h6.500M12.500 5H14M2 11h1.500M7.500 11H14" /><circle cx="10.500" cy="5" r="2" /><circle cx="5.500" cy="11" r="2" /></>,
  back: <path d="M9.500 3.500 5 8l4.500 4.500" />,
  copy: <><rect x="5.500" y="5.500" width="8" height="8" rx="2" /><path d="M10.500 3.200A1.700 1.700 0 0 0 9 2.500H4.200A1.700 1.700 0 0 0 2.500 4.200V9c0 .7.3 1.200.7 1.500" /></>,
  done: <path d="m3 8.500 3.200 3.200L13 4.800" />,
  more: <g fill="currentColor" stroke="none"><circle cx="3.500" cy="8" r="1.250" /><circle cx="8" cy="8" r="1.250" /><circle cx="12.500" cy="8" r="1.250" /></g>,
  reload: <path d="M13.4 6.1A5.7 5.7 0 1 0 13.5 10.1M13.4 2.6v3.5H9.9" />,
}
const Icon = ({ name }) => <svg width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">{shapes[name]}</svg>

// A starting address fills at the pace of the project's last start, and holds
// short of full until the launcher says the site has answered.
function filled(site) {
  return 95 * (1 - Math.exp(-2.2 * Math.max(0, Date.now() - site.lastRun) / (site.startMs || 5000)))
}

function Address({ site, size }) {
  const name = <>{site.slug}<em>{shown(site.address).slice(site.slug.length)}</em></>
  const starting = site.state === 'starting'
  const style = { '--n': shown(site.address).length }
  if (starting) style['--p'] = filled(site)
  return <span className={`addr ${size} ${starting ? 'filling' : ''}`} data-move={`site-${site.slug}`} style={style}>
    {starting ? <><span className="base">{name}</span><span className="ink" aria-hidden="true">{name}</span></> : name}
  </span>
}

function Bar({ tone, onBack, backTo = 'Projects', children }) {
  return <header className="bar" data-tone={tone} data-move="bar">
    {onBack && <button className="back" onClick={onBack}><Icon name="back" />{backTo}</button>}
    <div className="push" />
    {children}
  </header>
}

function Field({ tone, children }) {
  return <section className="field" data-tone={tone}>
    <div className="field-bg" data-move="field" />
    <div className="field-body" data-move="field-body">{children}</div>
  </section>
}

function Menu({ items }) {
  const [open, setOpen] = useState(false)
  const root = useRef(null)
  const buttons = () => [...root.current.querySelectorAll('[role="menuitem"]')]

  useEffect(() => {
    if (!open) return
    buttons()[0]?.focus()
    const outside = event => { if (!root.current.contains(event.target)) setOpen(false) }
    document.addEventListener('pointerdown', outside)
    return () => document.removeEventListener('pointerdown', outside)
  }, [open])

  function keys(event) {
    if (!open) return
    const step = { ArrowDown: 1, ArrowUp: -1 }[event.key]
    if (step) {
      event.preventDefault()
      const all = buttons()
      all[(all.indexOf(document.activeElement) + step + all.length) % all.length].focus()
    }
    if (event.key === 'Escape' || event.key === 'Tab') {
      event.stopPropagation()
      setOpen(false)
      root.current.querySelector('.icon').focus()
    }
  }

  return <div className="menu-root" ref={root} onKeyDown={keys}>
    <button className="icon" aria-label="More actions" aria-haspopup="menu" aria-expanded={open} onClick={() => setOpen(!open)}><Icon name="more" /></button>
    {open && <div className="menu" role="menu">
      {items.map(([label, run]) => <button key={label} role="menuitem" onClick={() => { setOpen(false); run() }}>{label}</button>)}
    </div>}
  </div>
}

/* ---------- projects ---------- */
function Row({ site, actions }) {
  const [verb, run] = isMissing(site) ? ['Locate', actions.locate]
    : site.state === 'running' ? ['Open', actions.open]
    : site.state === 'starting' ? ['Stop', actions.stop]
    : site.state === 'stopping' ? ['Stop', null]
    : [site.state === 'failed' ? 'Try again' : 'Start', actions.start]
  return <li className="row" data-project={site.id}>
    <button className="open" onClick={() => actions.show(site)} aria-label={`${shown(site.address)}, ${says(site)}. Show project`}><Address site={site} size={isOn(site) ? 'lg' : 'sm'} /></button>
    <span className={`says ${isBad(site) ? 'alert' : ''}`}>{says(site)}</span>
    <button className="btn" disabled={!run} onClick={() => run(site)} aria-label={`${verb} ${site.slug}`}>{verb}</button>
  </li>
}

function Discovery({ servers, loading, error, reloading, onReload, onAdd, onOpen, onStop, stopping, busy, searching }) {
  return <section className="discovery" aria-label="Discovered dev servers">
    <div className="discovery-heading">
      <h2>Discovered dev servers</h2>
      <button type="button" className="icon reload" aria-label="Rediscover dev servers" title="Rediscover dev servers"
        aria-busy={reloading || undefined} aria-disabled={reloading || undefined} onClick={onReload}><Icon name="reload" /></button>
    </div>
    <p className="sr" role="status">{reloading ? 'Scanning for dev servers' : `${servers.length} dev servers available to add`}</p>
    {error && <p className="lead" role="alert">{error}</p>}
    {servers.length ? <ul>{servers.map(server => <li key={server.url} className="discovery-row">
      <div className="discovery-identity">
        {server.folder && <span className="discovery-name">{server.name}</span>}
        <button type="button" className={server.folder ? 'link discovery-url' : 'link discovery-name'} onClick={() => onOpen(server)} aria-label={`Open ${hostAndPort(server.url)}`}>{hostAndPort(server.url)}</button>
        <span className="discovery-path" title={server.folder}>{server.folder ? tidy(server.folder) : 'Project folder unknown'}</span>
      </div>
      <div className="discovery-actions">
        {server.id && <button type="button" className="btn" aria-label={`Stop server at ${hostAndPort(server.url)}`} disabled={stopping === server.id} onClick={() => onStop(server.id)}>Stop</button>}
        <button type="button" className={server.folder && server.command && !server.review ? 'btn main' : 'btn'} disabled={busy === server.url}
          onClick={() => onAdd(server)}>{!server.folder ? 'Choose folder' : server.command && !server.review ? 'Add project' : 'Review project'}</button>
      </div>
    </li>)}</ul> : !error && <p className="lead">{loading ? 'Scanning for dev servers…' : searching ? 'No discovered servers match.' : 'No new dev servers found.'}</p>}
  </section>
}

function Projects({ sites, discovered, reloading, scanError, onReload, onAdd, onOpenServer, onStopServer, stopping, adding, added, boot, connection, onRetry, onImport, onSettings, actions, notice }) {
  const [query, setQuery] = useState(null)
  const input = useRef(null)
  const q = (query || '').trim().toLowerCase()
  const shown = sites.filter(site => !q || site.slug.includes(q) || site.name.toLowerCase().includes(q))
  const on = shown.filter(isOn)
  const off = shown.filter(site => !isOn(site)).sort((a, b) => isBad(b) - isBad(a))
  const servers = (discovered || []).filter(server => !q || [server.name, server.folder, server.url].some(value => value?.toLowerCase().includes(q)))
  const hasEntries = !!(sites.length || discovered?.length)

  useLayoutEffect(() => {
    if (added) document.querySelector(`[data-project="${added}"] .open`)?.focus({ preventScroll: true })
  }, [added, sites.length])

  useEffect(() => {
    if (!hasEntries) return
    function keys(event) {
      if ((event.metaKey || event.ctrlKey) && event.key === 'f') {
        event.preventDefault()
        setQuery(current => current ?? '')
        input.current?.focus()
      }
      if (event.key === 'Escape') setQuery(null)
    }
    document.addEventListener('keydown', keys)
    return () => document.removeEventListener('keydown', keys)
  }, [hasEntries])

  if (boot !== 'ready') return <>
    <Bar tone={boot === 'error' ? 'trouble' : 'rest'} />
    <Field tone={boot === 'error' ? 'trouble' : 'rest'}>
      {boot === 'error'
        ? <><h1 className="quiet">Local Sites couldn’t start</h1><p className="lead" role="alert">{connection}</p><div className="deeds"><button className="btn main" onClick={onRetry}>Try again</button></div></>
        : <p className="lead late" role="status">Starting Local Sites</p>}
    </Field>
  </>

  const tone = on.length || servers.length ? 'on' : 'rest'
  return <>
    <Bar tone={tone}>
      {hasEntries && (query === null
        ? <button className="icon" onClick={() => setQuery('')} aria-label="Find a project" title="Find a project"><Icon name="find" /></button>
        : <label className="find"><Icon name="find" /><input ref={input} autoFocus type="search" value={query} placeholder="Find a project" aria-label="Find a project" onChange={event => setQuery(event.target.value)} onBlur={() => { if (!query) setQuery(null) }} /></label>)}
      <button className="icon" onClick={onSettings} aria-label="Settings" title="Settings"><Icon name="settings" /></button>
      <button className="btn" onClick={onImport}>Import project</button>
    </Bar>
    {notice}
    <h1 className="sr">Projects</h1>
    <Field tone={tone}>
      {on.length > 0 && <ul>{on.map(site => <Row key={site.id} site={site} actions={actions} />)}</ul>}
      {(discovered !== undefined) && <Discovery servers={servers} loading={discovered === null} error={scanError} reloading={reloading}
        onReload={onReload} onAdd={onAdd} onOpen={onOpenServer} onStop={onStopServer} stopping={stopping} busy={adding} searching={!!q} />}
      {discovered === undefined && !on.length && <p className="quiet">Nothing running</p>}
    </Field>
    {(sites.length > 0 || discovered !== undefined) && <div className="sheet">{off.length > 0 && <ul>{off.map(site => <Row key={site.id} site={site} actions={actions} />)}</ul>}</div>}
  </>
}

/* ---------- one project ---------- */
function Log({ site }) {
  const [log, setLog] = useState(null)
  const box = useRef(null)
  const follow = useRef(true)

  useEffect(() => {
    let active = true, timer
    async function read() {
      try {
        const next = await launcher().Logs(site.id)
        // Dev servers colour their output. The escape codes mean nothing here.
        if (active) setLog(next.replace(/\x1b\[[0-9;?]*[A-Za-z]/g, ''))
      } catch { /* the connection notice covers this */ }
      if (active) timer = setTimeout(read, 1000)
    }
    read()
    return () => { active = false; clearTimeout(timer) }
  }, [site.id])

  useLayoutEffect(() => {
    if (follow.current && box.current) box.current.scrollTop = box.current.scrollHeight
  }, [log])

  if (log === null) return null
  if (!log.trim()) return <p className="hint">{site.lastRun ? 'No output yet.' : 'Output from the startup command appears here.'}</p>
  return <pre className="log" ref={box} tabIndex={0} aria-label="Log" onScroll={event => {
    const { scrollTop, clientHeight, scrollHeight } = event.currentTarget
    follow.current = scrollHeight - scrollTop - clientHeight < 24
  }}>{log.trimEnd()}</pre>
}

function FolderLine({ id, folder, locked, onChange, absolute, changeLabel = 'Change' }) {
  return <div className="line"><label htmlFor={id}>Folder</label><div className="pair">
    <input className="box code" id={id} value={absolute ? folder : tidy(folder)} title={folder} readOnly />
    {!locked && <button type="button" className="btn" onClick={onChange}>{changeLabel}</button>}
  </div></div>
}

function Startup({ site, canEdit, onSite, onRemove, toast }) {
  const [folder, setFolder] = useState(site.folder)
  const [command, setCommand] = useState(site.command)
  const [url, setURL] = useState(site.url)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const locked = isOn(site) && !site.external || !canEdit
  const dirty = folder !== site.folder || command !== site.command || url !== site.url

  async function choose() {
    try {
      const path = await launcher().ChooseFolder()
      if (path) setFolder(path)
    } catch (failure) { setError(text(failure)) }
  }
  async function save(event) {
    event.preventDefault()
    setBusy(true)
    setError('')
    try {
      const saved = await launcher().UpdateStartup(site.id, { folder, command, url })
      setFolder(saved.folder); setCommand(saved.command); setURL(saved.url)
      onSite(saved)
      toast('Saved')
    } catch (failure) { setError(text(failure)) }
    setBusy(false)
  }

  return <>
    <form className="form" onSubmit={save}>
      <FolderLine id="folder" folder={folder} locked={locked} onChange={choose} />
      <div className="line"><label htmlFor="command">Startup command</label><input className="box code" id="command" required value={command} readOnly={locked} spellCheck={false} autoComplete="off" onChange={event => setCommand(event.target.value)} /></div>
      <div className="line"><label htmlFor="url">Runs at</label><input className="box code" id="url" required type="url" value={url} readOnly={locked} spellCheck={false} autoComplete="off" onChange={event => setURL(event.target.value)} /></div>
      {error && <p className="error" role="alert">{error}</p>}
      <div className="after">{locked
        ? <span className="hint">{canEdit ? 'Stop the project to change these.' : 'Restart the launcher to change these.'}</span>
        : <button className="btn main" disabled={!dirty || busy}>Save</button>}</div>
    </form>
    {!locked && <p className="remove"><button className="link" onClick={onRemove}>Remove from Local Sites</button>Your files stay where they are.</p>}
  </>
}

function Project({ site, tab, onTab, onBack, canEdit, onSite, onRemove, actions, toast, notice }) {
  const [copied, setCopied] = useState(false)
  const missing = isMissing(site)
  const tone = isOn(site) ? 'on' : isBad(site) ? 'trouble' : 'rest'

  useEffect(() => {
    if (!copied) return
    const timer = setTimeout(() => setCopied(false), 1400)
    return () => clearTimeout(timer)
  }, [copied])

  async function copy() {
    try {
      await launcher().CopyAddress(site.address)
      setCopied(true)
    } catch { toast('Couldn’t copy the address') }
  }

  const lead = missing ? <><strong>{tidy(site.folder)} isn’t there any more.</strong> Show Local Sites where it went and {shown(site.address)} keeps working.</>
    : site.state === 'failed' ? <><strong>{site.message}</strong>{/^Port \d+ is already in use/.test(site.message) && ' Quit the app that’s using it and try again, or change the port in Startup.'}</>
    : site.state === 'starting' ? 'Starting'
    : says(site)

  return <>
    <Bar tone={tone} onBack={onBack} />
    {notice}
    <Field tone={tone}>
      <div className="title-line">
        <h1><Address site={site} size="xl" /></h1>
        <button className="icon" onClick={copy} aria-label={copied ? 'Address copied' : 'Copy address'} title="Copy address"><Icon name={copied ? 'done' : 'copy'} /></button>
      </div>
      <p className="lead" role="status">{lead}</p>
      <div className="deeds">
        {site.state === 'running' && <button className="btn main" onClick={() => actions.open(site)}>Open</button>}
        {isOn(site) && !site.external && <button className="btn" disabled={site.state === 'stopping'} onClick={() => actions.stop(site)}>Stop</button>}
        {site.externalId && <button className="btn" disabled={actions.stopping === site.externalId} onClick={() => actions.stopExternal(site.externalId)}>Stop server</button>}
        {missing && <button className="btn main" disabled={!canEdit} onClick={() => actions.locate(site)}>Locate folder</button>}
        {!missing && site.state === 'failed' && <button className="btn main" onClick={() => actions.start(site)}>Try again</button>}
        {site.state === 'stopped' && <button className="btn main" onClick={() => actions.start(site)}>Start</button>}
        {canEdit && !site.external && !missing && ['running', 'starting', 'failed'].includes(site.state) && <Menu items={[
          ...(site.state === 'failed' ? [] : [['Restart', () => actions.restart(site, false)]]),
          ['Force restart', () => actions.restart(site, true)],
        ]} />}
      </div>
    </Field>
    <div className={`sheet ${tab === 'log' ? 'fill' : ''}`}>
      <div className="tabs" role="tablist" aria-label="Project" onKeyDown={event => {
        if (event.key !== 'ArrowLeft' && event.key !== 'ArrowRight') return
        const next = tab === 'log' ? 'startup' : 'log'
        onTab(next)
        event.currentTarget.querySelector(`#tab-${next}`).focus()
      }}>
        {[['log', 'Log'], ['startup', 'Startup']].map(([id, label]) => <button key={id} id={`tab-${id}`} role="tab" aria-controls="panel" aria-selected={tab === id} tabIndex={tab === id ? 0 : -1} onClick={() => onTab(id)}>{label}</button>)}
      </div>
      <div className="panel" role="tabpanel" id="panel" aria-labelledby={`tab-${tab}`}>
        {tab === 'log' ? (site.external ? <p className="hint">Output appears where this server was started.</p> : <Log site={site} />)
          : <Startup key={[site.folder, site.command, site.url].join('\n')} site={site} canEdit={canEdit} onSite={onSite} onRemove={onRemove} toast={toast} />}
      </div>
    </div>
  </>
}

/* ---------- import ---------- */
const defaultImportURL = 'http://localhost:3000'

function freeName(folder, sites) {
  const base = slugify(baseName(folder)).slice(0, 40).replace(/^-|-$/g, '') || 'project'
  const taken = name => name === 'hello' || sites.some(site => site.slug === name || site.name.toLowerCase() === name)
  let name = base
  for (let number = 2; taken(name); number++) name = `${base}-${number}`
  return { name, clash: name === base ? '' : base }
}

function Import({ mac, usingStart, draft, sites, suffix, onBack, onDone, onFolder }) {
  const [name, setName] = useState(draft.name)
  const [command, setCommand] = useState(draft.command)
  const [url, setURL] = useState(draft.url)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const slug = name.replace(/^-|-$/g, '')
  const owner = slug === 'hello' || sites.some(site => site.slug === slug || site.name.toLowerCase() === slug)

  async function submit(event) {
    event.preventDefault()
    setBusy(true)
    setError('')
    try {
      const localURL = mac && !url.trim() ? defaultImportURL : url
      onDone(await launcher().ImportProject({ name: slug, folder: draft.folder, command, url: localURL }))
    } catch (failure) {
      setError(text(failure))
      setBusy(false)
    }
  }

  return <>
    <Bar tone="rest" onBack={onBack} />
    <Field tone="rest">
      <h1 className="sr">Import project</h1>
      <label className="name-it addr xl" style={{ '--n': Math.max(10, name.length + suffix.length) }}>
        <input autoFocus={!draft.server} value={name} size={Math.max(1, name.length)} maxLength={48} placeholder="name" aria-label="Address" aria-describedby="name-note" form="import" required spellCheck={false} autoComplete="off" autoCapitalize="off"
          onFocus={event => event.target.setSelectionRange(99, 99)} onChange={event => setName(slugify(event.target.value))} /><em>{suffix}</em>
      </label>
      <p className="lead" id="name-note" role="status">{owner ? `${slug}${suffix} is already in use. Try a different name.`
        : draft.clash && name === draft.name ? `${draft.clash}${suffix} is taken, so this one gets its own name. Edit it if you’d like another.`
        : `${usingStart ? 'This is what you’ll type in your browser.' : 'This is your project’s address.'} Edit it if you’d like another.`}</p>
    </Field>
    <div className="sheet">
      <form className="form" id="import" onSubmit={submit}>
        <FolderLine id="folder" folder={draft.folder} onChange={onFolder} absolute changeLabel="Browse…" />
        <div className="line"><label htmlFor="command">Startup command</label><input className="box code" id="command" required autoFocus={!!draft.server} value={command} placeholder="npm run dev" spellCheck={false} autoComplete="off" onChange={event => setCommand(event.target.value)} /></div>
        <div className="line"><label htmlFor="url">Runs at</label><input className="box code" id="url" required={!mac} type="url" value={url} placeholder={defaultImportURL} spellCheck={false} autoComplete="off" onChange={event => setURL(event.target.value)} /></div>
        {error && <p className="error" role="alert">{error}</p>}
        <div className="after"><button className="btn main" disabled={busy || !slug || owner}>{draft.server ? 'Add project' : usingStart ? 'Import and open' : 'Import'}</button><button type="button" className="btn" onClick={onBack} disabled={busy}>Cancel</button></div>
      </form>
    </div>
  </>
}

/* ---------- first-time setup ---------- */
const Facts = ({ title, rows }) => <><h2 className="facts-title">{title}</h2><dl className="facts">{rows.map(([name, detail]) => <div key={name}><dt>{name}</dt><dd>{detail}</dd></div>)}</dl></>

const setupSteps = [
  { key: 'addresses', label: 'Allow .start addresses on this computer' },
  { key: 'login', label: 'Start Local Sites when you log in' },
  { key: 'verified', label: 'Check that hello.start opens' },
]

function Setup({ mac, stage, completed, error, onRun, onSkip, onImport, onDone, hasSites, onBack }) {
  if (stage === 'working') {
    const done = setupSteps.findIndex(step => step.key === completed) + 1
    const messages = [
      mac ? 'Enter your password when your Mac asks to set up .start addresses.' : 'Choose Yes when Windows asks to set up .start addresses.',
      'Setting up Local Sites to start when you log in…',
      'Checking that hello.start opens on this computer…',
      'Refreshing your project addresses…',
    ]
    return <><Bar tone="on" /><Field tone="on">
      <h1 className="quiet">Setting up addresses</h1>
      <p className="lead" role="status">{messages[done]}</p>
    </Field>
    <div className="sheet">
      <ol className="setup-steps" aria-label="Setup progress">{setupSteps.map(({ key, label }, index) =>
        <li key={key} className={index < done ? 'done' : ''} aria-current={index === done ? 'step' : undefined}>
          <span aria-hidden="true">{index < done ? '✓' : index + 1}</span>
          {index < done && <b className="sr">Complete. </b>}{label}
        </li>
      )}</ol>
    </div></>
  }
  if (stage === 'ready') return <><Bar tone="on" /><Field tone="on">
    <h1 className="addr xl" style={{ '--n': 11 }}>hello<em>.start</em></h1>
    <p className="lead" role="status">Addresses work on this {mac ? 'Mac' : 'PC'}. {hasSites ? 'Your projects are ready to open by name.' : 'Choose a project folder to give it a .start address.'}</p>
    <div className="deeds"><button className="btn main" onClick={hasSites ? onDone : onImport}>{hasSites ? 'Go to projects' : 'Import project'}</button><button className="btn" onClick={() => launcher().OpenWelcome()}>Open hello.start</button></div>
  </Field></>
  if (stage === 'declined' || stage === 'failed') return <><Bar tone={stage === 'failed' ? 'trouble' : 'rest'} /><Field tone={stage === 'failed' ? 'trouble' : 'rest'}>
    <h1 className="quiet">{stage === 'failed' ? 'Addresses aren’t ready' : 'Nothing was changed'}</h1>
    <p className="lead" role="alert">{stage === 'failed' ? error : 'You can still open projects from this app. Set up addresses whenever you want to type them in a browser.'}</p>
    <div className="deeds"><button className="btn main" onClick={onRun}>Try again</button><button className="btn" onClick={onSkip}>Continue without addresses</button></div>
  </Field></>
  return <>
    <Bar tone="rest" onBack={onBack} />
    <Field tone="rest">
      <h1 className="quiet">Open projects by name</h1>
      <p className="lead">Visit my-app.start to start a project from your browser. {mac ? 'Your Mac asks for permission to route .start addresses to this Mac.' : 'Windows asks for permission to route .start addresses to this PC.'}</p>
      <div className="deeds"><button className="btn main" onClick={onRun}>Set up addresses</button>{!onBack && <button className="btn" onClick={onSkip}>Not now</button>}</div>
    </Field>
    <div className="sheet">
      <Facts title={`What this adds to your ${mac ? 'Mac' : 'PC'}`} rows={[
        ['A rule for .start names', 'Only addresses ending in .start. Everything else is untouched.'],
        ...(mac ? [
          ['A small service on port 80', 'Listens on this Mac only, never your network.'],
          ['A login item', 'So addresses still work after you restart.'],
        ] : [
          ['An answer for those names', 'From this PC only, while Local Sites runs in the background.'],
          ['A startup app', 'So addresses still work after you restart.'],
        ]),
      ]} />
      <p className="hint foot">You can turn this off in Settings. Your projects still open from the app.</p>
    </div>
  </>
}

function Move() {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  async function go() {
    setBusy(true)
    try { await launcher().MoveToApplications() } catch (failure) { setError(text(failure)); setBusy(false) }
  }
  return <><Bar tone="rest" /><Field tone="rest">
    <h1 className="quiet">Move Local Sites to Applications</h1>
    <p className="lead" role="status">{error || 'It’s running from a temporary place, so it would stop working later.'}</p>
    <div className="deeds"><button className="btn main" disabled={busy} onClick={go}>{busy ? 'Moving' : 'Move and reopen'}</button></div>
  </Field></>
}

/* ---------- settings ---------- */
function ExcludedPorts({ onSave }) {
  const [saved, setSaved] = useState(null)
  const [draft, setDraft] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [message, setMessage] = useState('')

  useEffect(() => {
    let active = true
    launcher().ExcludedPorts().then(ports => {
      if (!active) return
      const value = (ports || []).join(', ')
      setSaved(value)
      setDraft(value)
    }, failure => { if (active) setError(text(failure)) })
    return () => { active = false }
  }, [])

  async function save(event) {
    event.preventDefault()
    setError('')
    setMessage('')
    const values = draft.trim().split(/[\s,]+/).filter(Boolean)
    const ports = values.map(Number)
    if (values.some((value, index) => !/^\d+$/.test(value) || ports[index] < 1 || ports[index] > 65535)) {
      setError('Enter port numbers from 1 to 65535.')
      return
    }
    setBusy(true)
    try {
      const updated = await onSave(ports)
      const value = updated.join(', ')
      setSaved(value)
      setDraft(value)
      setMessage('Excluded ports saved.')
    } catch (failure) {
      setError(text(failure))
    } finally {
      setBusy(false)
    }
  }

  return <form className="pref excluded-ports" onSubmit={save}>
    <div className="excluded-heading">
      <label htmlFor="excluded-ports">Excluded ports</label>
      <p id="excluded-note">Skip these ports during discovery. Separate ports with commas or spaces.</p>
    </div>
    <input className="box code" id="excluded-ports" autoComplete="off" spellCheck={false} aria-describedby="excluded-note" aria-invalid={!!error}
      value={draft} disabled={saved === null || busy} placeholder="3000, 5173" onChange={event => { setDraft(event.target.value); setMessage(''); setError('') }} />
    <button className="btn" type="submit" disabled={saved === null || busy || saved === draft}>{busy ? 'Saving…' : 'Save'}</button>
    {error && <p className="error" role="alert">{error}</p>}
    {message && <p className="hint" role="status">{message}</p>}
  </form>
}

function Settings({ onBack, mac, usingStart, available, current, onExcludedPorts, onSetUp, onTurnOff, onRestart, onUninstall, onAbout, notice }) {
  const [busy, setBusy] = useState('')
  const [error, setError] = useState('')
  const [atLogin, setAtLogin] = useState(null)
  const [look, setLook] = useState('')
  useEffect(() => {
    launcher().StartsAtLogin().then(setAtLogin, () => {})
    launcher().Appearance().then(setLook, () => {})
  }, [])

  async function run(name, work) {
    setBusy(name)
    setError('')
    try { await work() } catch (failure) { if (text(failure) !== 'declined') setError(text(failure)) }
    setBusy('')
  }

  return <>
    <Bar tone="rest" onBack={onBack} />
    {notice}
    <Field tone="rest"><h1 className="quiet">Settings</h1></Field>
    <div className="sheet"><div className="prefs">
      <div className="pref">
        <p id="look-label">Appearance</p>
        <div className="looks" role="radiogroup" aria-labelledby="look-label">
          {['system', 'light', 'dark'].map(name => <label key={name}><input type="radio" name="look" checked={look === name} onChange={() => run('', async () => {
            setLook(name)
            applyLook(name)
            await launcher().SetAppearance(name)
          })} />{name[0].toUpperCase() + name.slice(1)}</label>)}
        </div>
      </div>
      <div className="pref">
        <div><p id="start-label">Use .start addresses</p><p>{!available ? 'Not available with the launcher that’s running.'
          : usingStart ? 'Type an address like my-app.start in any browser to open the project.' : 'Off, so projects only open from this app.'}</p></div>
        <button className="switch" role="switch" aria-checked={usingStart} aria-labelledby="start-label" disabled={!available || Boolean(busy)} onClick={() => usingStart ? run('domains', onTurnOff) : onSetUp()} />
      </div>
      <div className="pref">
        <div><p id="login-label">Start when you log in</p><p>Keeps addresses working after you restart your {mac ? 'Mac' : 'PC'}.</p></div>
        <button className="switch" role="switch" aria-checked={Boolean(atLogin)} aria-labelledby="login-label" disabled={atLogin === null || Boolean(busy)} onClick={() => run('login', async () => {
          await launcher().SetStartsAtLogin(!atLogin)
          setAtLogin(!atLogin)
        })} />
      </div>
      {current && <ExcludedPorts onSave={onExcludedPorts} />}
      <div className="pref">
        <div><p>Launcher</p><p>Runs in the background when this window is closed. Restarting it stops running projects.</p></div>
        <button className="btn" disabled={Boolean(busy)} onClick={() => run('launcher', onRestart)}>{busy === 'launcher' ? 'Restarting' : 'Restart'}</button>
      </div>
      <div className="pref">
        <div><p>Local Sites</p><p>Version, release notes and updates.</p></div>
        <button className="btn" onClick={onAbout}>About Local Sites</button>
      </div>
      {error && <p className="error" role="alert">{error}</p>}
      {mac && <p className="remove"><button className="link" onClick={onUninstall}>Uninstall Local Sites</button></p>}
    </div></div>
  </>
}

function About({ mac, onBack }) {
  const [build, setBuild] = useState(null)
  const [update, setUpdate] = useState({ checking: false, status: '' })

  useEffect(() => {
    launcher().BuildInfo().then(setBuild, () => setBuild({}))
  }, [])

  async function check() {
    setUpdate({ checking: true, status: 'Checking for updates…' })
    try {
      const version = await launcher().CheckForUpdate()
      setUpdate({ version, status: version ? `Version ${version} is available.` : 'Local Sites is up to date.' })
    } catch (failure) {
      setUpdate({ status: text(failure) })
    }
  }

  async function download() {
    const version = update.version
    try {
      await launcher().DownloadUpdate(version)
    } catch (failure) {
      setUpdate(current => current.version === version ? { ...current, status: text(failure) } : current)
    }
  }

  return <>
    <Bar tone="rest" backTo="Settings" onBack={onBack} />
    <Field tone="rest"><h1 className="quiet">About Local Sites</h1></Field>
    <div className="sheet"><div className="prefs about">
      <Facts title="This installation" rows={[
        ['Version', build === null ? 'Loading…' : build.version || (build.arch ? 'Development build' : 'Unavailable')],
        ['Platform', mac ? 'macOS' : 'Windows'],
        ...(build?.arch ? [['Architecture', build.arch === 'amd64' ? 'x64' : build.arch]] : []),
      ]} />
      <div className="pref">
        <div><p>App updates</p><p>Check GitHub for the latest Local Sites release.</p></div>
        <button className="btn" disabled={!build?.version || update.checking} onClick={check}>Check for updates</button>
      </div>
      <p className="about-status" role="status">{update.status}</p>
      {update.version && <>
        <p>{mac ? 'Quit Local Sites, then open the downloaded disk image and replace the app in Applications.' : 'Save your work and run the downloaded installer. It closes Local Sites and stops running projects.'}</p>
        <div className="about-links">
          <button className="btn main" onClick={download}>Download update</button>
          <button className="link" onClick={() => launcher().OpenReleaseNotes(update.version)}>What’s new</button>
        </div>
      </>}
      <div className="about-links">
        <button className="link" onClick={() => launcher().OpenReleaseNotes(build?.version || '')}>Release notes</button>
        <button className="link" onClick={() => launcher().OpenWebsite()}>Local Sites website</button>
      </div>
    </div></div>
  </>
}

function Uninstall({ onBack }) {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  async function go() {
    setBusy(true)
    setError('')
    try { await launcher().Uninstall() } catch (failure) {
      setError(text(failure) === 'declined' ? 'Nothing was changed.' : text(failure))
      setBusy(false)
    }
  }
  return <>
    <Bar tone="rest" backTo="Settings" onBack={busy ? undefined : onBack} />
    <Field tone="rest">
      <h1 className="quiet">Uninstall Local Sites</h1>
      <p className="lead" role="status">{error || 'This stops running projects and removes everything Local Sites added.'}</p>
      <div className="deeds"><button className="btn main" disabled={busy} onClick={go}>{busy ? 'Uninstalling' : 'Uninstall'}</button><button className="btn" disabled={busy} onClick={onBack}>Cancel</button></div>
    </Field>
    <div className="sheet">
      <Facts title="What goes" rows={[
        ['The app', 'Moved to the Bin.'],
        ['.start addresses', 'The rule, the service and the login item.'],
        ['Project list and logs', 'Deleted. Your project folders stay where they are.'],
      ]} />
    </div>
  </>
}

/* ---------- app ---------- */
function App() {
  const [sites, setSites] = useState([])
  const [servers, setServers] = useState(null)
  const [reloading, setReloading] = useState(false)
  const [scanError, setScanError] = useState('')
  const [adding, setAdding] = useState('')
  const [stopping, setStopping] = useState('')
  const [added, setAdded] = useState(null)
  const scan = useRef(null)
  const manualScan = useRef(false)
  const [view, setView] = useState({ screen: 'projects' })
  const [boot, setBoot] = useState('starting')
  const [connection, setConnection] = useState('')
  const [pattern, setPattern] = useState('')
  const [current, setCurrent] = useState(true)
  const [attempt, setAttempt] = useState(0)
  const [mac, setMac] = useState(true)
  const [message, setMessage] = useState(null)
  const [setupSkipped, setSetupSkipped] = useState(() => localStorage.getItem('skip-address-setup') === 'yes')
  const [setup, setSetup] = useState({ stage: 'ask', error: '' })
  const sitesNow = useRef(sites)
  sitesNow.current = sites
  const site = sites.find(item => item.id === view.id)
  const suffix = shown(pattern).replace('{project}', '') || '.localhost'
  const usingStart = pattern.endsWith('.start')
  const canSetUp = current && (usingStart || pattern.endsWith('.localhost:17380'))

  const toast = useCallback((words, undo) => setMessage({ words, undo }), [])
  useEffect(() => {
    if (!message) return
    const timer = setTimeout(() => setMessage(null), message.undo ? 8000 : 3200)
    return () => clearTimeout(timer)
  }, [message])

  // Animate only when something actually changes place. Most refreshes change nothing.
  const show = useCallback(list => {
    const next = list || []
    const shape = items => items.map(item => item.id + item.state).join()
    if (shape(next) === shape(sitesNow.current)) setSites(next)
    else move(() => setSites(next))
  }, [])
  const showOne = useCallback(next => {
    const now = sitesNow.current
    show(now.some(item => item.id === next.id) ? now.map(item => item.id === next.id ? next : item) : [...now, next])
  }, [show])

  const scanServers = useCallback(async (force = false) => {
    if (force && manualScan.current) return
    if (force) {
      manualScan.current = true
      setReloading(true)
    }
    if (!scan.current) {
      scan.current = launcher().DevServers(force).then(list => {
        setServers(list || [])
        setScanError('')
      }, failure => setScanError(text(failure))).finally(() => { scan.current = null })
    }
    if (force) {
      await Promise.all([scan.current, new Promise(done => setTimeout(done, 450))])
      setReloading(false)
      manualScan.current = false
    } else {
      await scan.current
    }
  }, [])

  useEffect(() => {
    if (boot !== 'ready' || !current) return
    let active = true, timer
    async function discover() {
      if (!document.hidden) await scanServers()
      if (active) timer = setTimeout(discover, 5000)
    }
    function visible() { if (!document.hidden) scanServers() }
    document.addEventListener('visibilitychange', visible)
    discover()
    return () => {
      active = false
      clearTimeout(timer)
      document.removeEventListener('visibilitychange', visible)
    }
  }, [boot, current, scanServers])

  // The launcher rechecks its routing about once a second.
  const waitForAddresses = useCallback(async on => {
    let next = ''
    for (let tries = 0; tries < 12; tries++) {
      next = await launcher().AddressPattern()
      if (next.endsWith('.start') === on) break
      await new Promise(done => setTimeout(done, 250))
    }
    if (next.endsWith('.start') !== on) {
      throw new Error('The launcher hasn’t picked up the change yet. Try again or restart it in Settings.')
    }
    const list = await launcher().Projects()
    return () => { setPattern(next); setSites(list || []) }
  }, [])

  const learn = useCallback(async list => {
    const supported = await launcher().LauncherCurrent()
    setCurrent(supported)
    try {
      setPattern(await launcher().AddressPattern())
    } catch {
      // Launchers from before this endpoint: read the pattern off a project.
      const first = list?.[0]
      setPattern(first ? first.address.replace(`//${first.slug}.`, '//{project}.') : '')
    }
  }, [])

  useEffect(() => {
    let active = true
    async function connect() {
      launcher().Appearance().then(applyLook, () => {})
      try {
        const onMac = await launcher().Mac()
        setMac(onMac)
        document.documentElement.dataset.platform = onMac ? 'mac' : 'windows'
        if (await launcher().NeedsMove()) return active && setBoot('move')
        const list = await launcher().Connect()
        if (!active) return
        await learn(list)
        if (!active) return
        setConnection('')
        move(() => { setSites(list || []); setBoot('ready') })
      } catch (failure) {
        if (active) { setConnection(text(failure)); setBoot('error') }
      }
    }
    connect()
    return () => { active = false }
  }, [attempt, learn])

  useEffect(() => {
    if (boot !== 'ready') return
    let active = true, timer
    async function refresh() {
      try {
        const list = await launcher().Projects()
        if (active) { show(list); setConnection('') }
      } catch {
        if (active) setConnection('The Local Sites launcher stopped responding.')
      }
      if (active) timer = setTimeout(refresh, 1000)
    }
    timer = setTimeout(refresh, 1000)
    return () => { active = false; clearTimeout(timer) }
  }, [boot, show])

  const go = useCallback(next => { move(() => setView(next)); document.getElementById('root').scrollTop = 0 }, [])
  const home = useCallback(() => go({ screen: 'projects' }), [go])

  useEffect(() => {
    if (view.screen === 'projects' || (view.screen === 'setup' && setup.stage === 'working')) return
    const keys = event => {
      if (event.key !== 'Escape' || event.defaultPrevented) return
      if (view.screen === 'about') go({ screen: 'settings' })
      else home()
    }
    document.addEventListener('keydown', keys)
    return () => document.removeEventListener('keydown', keys)
  }, [view.screen, setup.stage, go, home])

  // A failed start is already explained by the project's own state, so only
  // failures that leave no trace there need a message.
  async function act(id, work) {
    try {
      showOne(await work())
    } catch (failure) {
      let after
      try {
        const list = await launcher().Projects()
        show(list)
        after = list?.find(item => item.id === id)
      } catch { /* the connection notice covers this */ }
      if (!after || !isBad(after)) toast(text(failure))
    }
  }

  async function stopExternal(id) {
    if (stopping) return
    setStopping(id)
    try {
      if (await launcher().StopDevServer(id)) {
        toast('Stop requested')
        await scanServers(true)
      }
    } catch (failure) {
      toast(text(failure))
    } finally {
      setStopping('')
    }
  }

  const actions = {
    stopExternal, stopping,
    show: item => go({ screen: 'project', id: item.id, tab: 'log' }),
    open: item => launcher().OpenSite(item.id).catch(failure => toast(text(failure))),
    // Browsers search for a .start name until they've visited it once. Opening a
    // project starts it anyway, so the first start goes through the browser.
    start: item => usingStart && !item.opened ? actions.open(item) : act(item.id, () => launcher().Start(item.id)),
    stop: item => act(item.id, () => launcher().Stop(item.id)),
    restart: (item, force) => act(item.id, () => launcher().Restart(item.id, force)),
    locate: async item => {
      try {
        const folder = await launcher().ChooseFolder()
        if (!folder) return
        showOne(await launcher().UpdateStartup(item.id, { folder, command: item.command, url: item.url }))
        toast(`${item.slug} is back`)
      } catch (failure) { toast(text(failure)) }
    },
  }

  async function chooseImport(server) {
    try {
      const folder = await launcher().ChooseFolder()
      if (!folder) return
      const known = sitesNow.current.find(item => sameFolder(item.folder, folder, mac))
      if (known) {
        actions.show(known)
        return toast('You’ve already imported this folder')
      }
      const found = await launcher().Detect(folder)
      go({ screen: 'import', draft: { folder, ...freeName(folder, sitesNow.current), ...found, ...(server && { server, url: server.url }) } })
    } catch (failure) { toast(text(failure)) }
  }

  function addDiscovered(next) {
    move(() => {
      setSites([...sitesNow.current.filter(item => item.id !== next.id), next])
      setView({ screen: 'projects' })
      setAdded(next.id)
    })
    toast(`Added ${shown(next.address)}`)
  }

  async function importServer(server) {
    if (adding) return
    setAdding(server.url)
    try {
      if (!server.folder) return await chooseImport(server)
      const { name, clash } = freeName(server.folder, sitesNow.current)
      const draft = { name, clash, folder: server.folder, command: server.command || '', url: server.url, server }
      if (!draft.command || server.review) return go({ screen: 'import', draft })
      addDiscovered(await launcher().ImportProject({ name, folder: draft.folder, command: draft.command, url: draft.url }))
    } catch (failure) {
      toast(text(failure))
    } finally {
      setAdding('')
    }
  }

  async function remove(item) {
    try {
      await launcher().Remove(item.id)
      move(() => { setView({ screen: 'projects' }); setSites(sitesNow.current.filter(other => other.id !== item.id)) })
      toast(`Removed ${item.slug}`, async () => {
        setMessage(null)
        try {
          const { name, folder, command, url } = item
          showOne(await launcher().ImportProject({ name, folder, command, url }))
        } catch (failure) { toast(text(failure)) }
      })
    } catch (failure) { toast(text(failure)) }
  }

  async function restartLauncher() {
    const list = await launcher().RestartLauncher()
    await learn(list)
    setConnection('')
    show(list)
  }

  const offerSetup = canSetUp && !usingStart && !setupSkipped
  async function setUp() {
    setSetup({ stage: 'working', error: '' })
    setView({ screen: 'setup' })
    const unsubscribe = window.runtime.EventsOn('setup:completed', completed => {
      setSetup(previous => previous.stage === 'working' ? { ...previous, completed } : previous)
    })
    try {
      await launcher().TurnOnAddresses()
      const apply = await waitForAddresses(true)
      move(() => { apply(); setSetup({ stage: 'ready', error: '' }) })
    } catch (failure) {
      const declined = text(failure) === 'declined'
      move(() => setSetup({ stage: declined ? 'declined' : 'failed', error: declined ? '' : text(failure) }))
    } finally {
      unsubscribe()
    }
  }
  function skipSetup() {
    localStorage.setItem('skip-address-setup', 'yes')
    move(() => { setSetupSkipped(true); setSetup({ stage: 'ask', error: '' }); setView({ screen: 'projects' }) })
    toast('You can turn this on later in Settings')
  }
  const openSetup = () => { setSetup({ stage: 'ask', error: '' }); go({ screen: 'setup' }) }

  const notice = connection && boot === 'ready'
    ? <div className="notice" data-tone="trouble" role="alert"><span>{connection}</span><button className="btn" onClick={() => { setBoot('starting'); setAttempt(count => count + 1) }}>Reconnect</button></div>
    : boot === 'ready' && !current
      ? <div className="notice" data-tone="rest" role="status"><span>An older launcher is still running. Restart it to finish the update. Running projects will stop.</span><button className="btn" onClick={() => restartLauncher().catch(failure => toast(text(failure)))}>Restart launcher</button></div>
      : offerSetup && view.screen === 'projects'
        ? <div className="notice" data-tone="rest" role="status"><span>Set up addresses to open projects from any browser, like {sites[0]?.slug || 'my-app'}.start.</span><span className="notice-deeds"><button className="btn" onClick={skipSetup}>Not now</button><button className="btn main" onClick={openSetup}>Set up</button></span></div>
        : null

  let screen
  if (boot === 'move') screen = <Move />
  else if (boot === 'ready' && view.screen === 'setup') screen = <Setup {...setup} mac={mac} hasSites={sites.length > 0} onRun={setUp} onSkip={skipSetup} onImport={() => chooseImport()} onDone={home} onBack={home} />
  else if (boot === 'ready' && view.screen === 'uninstall') screen = <Uninstall onBack={() => go({ screen: 'settings' })} />
  else if (boot === 'ready' && view.screen === 'project' && site) screen = <Project key={site.id} site={site} tab={view.tab} onTab={tab => setView({ ...view, tab })} onBack={home} canEdit={current} onSite={showOne} onRemove={() => remove(site)} actions={actions} toast={toast} notice={notice} />
  else if (boot === 'ready' && view.screen === 'import') screen = <Import key={view.draft.folder} mac={mac} usingStart={usingStart} draft={view.draft} sites={sites} suffix={suffix} onBack={home} onFolder={() => chooseImport(view.draft.server)} onDone={next => {
    if (view.draft.server) return addDiscovered(next)
    move(() => { setSites([...sitesNow.current.filter(item => item.id !== next.id), next]); setView({ screen: 'project', id: next.id, tab: 'log' }) })
    if (usingStart) actions.open(next)
  }} />
  else if (boot === 'ready' && view.screen === 'settings') screen = <Settings onBack={home} mac={mac} usingStart={usingStart} available={canSetUp} current={current}
    onExcludedPorts={async ports => {
      const saved = await launcher().SetExcludedPorts(ports)
      await scan.current
      scanServers(true)
      return saved || []
    }}
    onSetUp={openSetup} onTurnOff={async () => { await launcher().TurnOffAddresses(); move(await waitForAddresses(false)) }} onRestart={restartLauncher} onUninstall={() => go({ screen: 'uninstall' })} onAbout={() => go({ screen: 'about' })} notice={notice} />
  else if (boot === 'ready' && view.screen === 'about') screen = <About mac={mac} onBack={() => go({ screen: 'settings' })} />
  else screen = <Projects sites={sites} boot={boot} connection={connection} onRetry={() => { setBoot('starting'); setAttempt(count => count + 1) }}
    onImport={() => chooseImport()} onSettings={() => go({ screen: 'settings' })} actions={actions} notice={notice}
    discovered={current ? servers?.filter(server => !server.folder || !sites.some(item => sameFolder(item.folder, server.folder, mac))) ?? null : undefined}
    onReload={() => scanServers(true)} reloading={reloading} scanError={scanError}
    onOpenServer={server => launcher().OpenDevServer(server.url).catch(failure => toast(text(failure)))}
    onStopServer={stopExternal} stopping={stopping} onAdd={importServer} adding={adding} added={added} />

  return <>
    {screen}
    <div className="toasts" role="status">{message && <div className="toast"><span>{message.words}</span>{message.undo && <button className="link" onClick={message.undo}>Undo</button>}</div>}</div>
  </>
}

createRoot(document.getElementById('root')).render(<App />)
