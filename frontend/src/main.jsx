import React, { useCallback, useEffect, useRef, useState } from 'react'
import { createRoot } from 'react-dom/client'
import { api, Field, pct } from './shared'
import { Analysis } from './analysis'
import { searchBusyLabel } from './search-progress'
import { editableReportInput, ReportView } from './report'
import { Inventory } from './inventory'
import { Agents } from './agents'
import { ModelCatalog } from './model-catalog'
import { Accounts, SyncProgress, syncing } from './account-sync'
import { Capture } from './capture'
import './style.css'

const nav = [
  ['analysis', '配装分析'],
  ['inventory', '驱动盘库'],
  ['agents', '代理人'],
  ['models', '建模状态'],
  ['capture', '截图采集'],
  ['history', '计算记录'],
  ['accounts', '米游社账号'],
]
function readRoute() {
  const [p, raw] = location.hash.slice(1).split('/')
  let item = ''
  try {
    item = decodeURIComponent(raw || '')
  } catch {}
  return { page: nav.some((v) => v[0] === p) ? p : 'analysis', item }
}
function NavIcon({ name }) {
  const strokes = {
    analysis: 'M4 19V5 M4 19h16 M8 14l4-5 4 2 4-6',
    inventory: 'M3 6h18v13H3z M3 10h18 M8 14h4',
    agents:
      'M15 20H3v-2a6 6 0 0 1 12 0v2 M13 7a4 4 0 1 1-8 0 4 4 0 0 1 8 0 M16 4a3 3 0 0 1 0 6 M17 13a5 5 0 0 1 4 5v2',
    models: 'M3 4h6a4 4 0 0 1 3 1.5A4 4 0 0 1 15 4h6v15h-6a4 4 0 0 0-3 1.5A4 4 0 0 0 9 19H3z M12 5.5v15',
    capture:
      'M3 8V4h5 M16 4h5v4 M21 16v4h-5 M8 20H3v-4 M16 12a4 4 0 1 1-8 0 4 4 0 0 1 8 0',
    history: 'M3 10a9 9 0 1 1 1 7 M3 4v6h6 M12 7v5l3 2',
    accounts:
      'M3 5h18v14H3z M7 10a2 2 0 1 0 4 0 2 2 0 1 0-4 0 M6 16c0-3 6-3 6 0 M15 9h3 M15 13h3',
  }
  return (
    <svg
      aria-hidden="true"
      width="19"
      height="19"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.7"
      strokeLinecap="round"
      strokeLinejoin="round"
    >
      <path d={strokes[name]} />
    </svg>
  )
}
function SavedReportPage({ page, ...props }) {
  const { ws, item, setAgent, go, act, busy } = props
  const [record, setRecord] = useState(null)
  const [error, setError] = useState('')
  const [attempt, setAttempt] = useState(0)
  const [openedAgent, setOpenedAgent] = useState('')
  useEffect(() => {
    const request = new AbortController()
    api('history_read', { id: item }, request.signal).then(data => {
      if (request.signal.aborted) return
      setRecord(data)
    }).catch(err => {
      if (!request.signal.aborted) setError(err.message)
    })
    return () => request.abort()
  }, [item, attempt])
  const input = record?.result?.input
  const available = input && ws.agents.some(a => a.name === input.agent)
  const sourceAgent = page === 'analysis' && available ? input.agent : ''
  useEffect(() => {
    if (sourceAgent === openedAgent) return
    if (sourceAgent) setAgent(sourceAgent)
    setOpenedAgent(sourceAgent)
  }, [sourceAgent, openedAgent, setAgent])
  if (sourceAgent && openedAgent === sourceAgent) {
    return <Analysis {...props} initialInput={editableReportInput(record.result)} sourceReport={record} />
  }
  return <>
    <div className="page-title">
      <h1>{page === 'history' ? '配装报告' : '配装分析'}</h1>
      <div className="actions">
        <button className="quiet" onClick={() => go('history')}>← 返回计算记录</button>
        {page === 'history' && available && <button className="primary" onClick={() => go('analysis', item)}>继续测试 ↗</button>}
      </div>
    </div>
    {error ? <div role="alert" className="notice">{error}<button onClick={() => {setError('');setAttempt(n => n+1)}}>重新读取</button></div>
      : !record && <p role="status">正在读取配装报告…</p>}
    {record && !available && <p className="hint">{input ? '当前账号需要导入'+input.agent+'才能继续测试。' : '旧版记录仅保存了报告文本。'}</p>}
    {page === 'history' && record?.result && <ReportView result={record.result} {...{ ws, go, act, busy }} />}
    {record?.legacyResult && <pre>{record.legacyParams}{'\n'}{record.legacyResult}</pre>}
  </>
}

function App() {
  const [{ page, item }, setRoute] = useState(readRoute)
  const [latestProgress, setProgress] = useState(null)
  const [ws, setWs] = useState(null),
    [agent, setAgent] = useState(
      () => sessionStorage.getItem('zzz-active-agent') || '',
    ),
    [notice, setNotice] = useState(''),
    [busy, setBusy] = useState('')
  const [auth, setAuth] = useState(false),
    [token, setToken] = useState(''),
    [offline, setOffline] = useState(false),
    [versionMismatch, setVersionMismatch] = useState(false)
  const serial = useRef(0),
    running = useRef(false)
  const refresh = useCallback(async () => {
    const n = ++serial.current
    try {
      const data = await api('workspace')
      if (n !== serial.current) return
      if (sessionStorage.getItem('zzz-profile') !== data.profileId) {
        setProgress(null)
      }
      sessionStorage.setItem('zzz-profile', data.profileId)
      setWs(data)
      setOffline(false)
      setVersionMismatch(false)
      setAuth(false)
      setAgent((a) =>
        data.agents.some((x) => x.name === a)
          ? a
          : [...data.agents].sort(
              (x, y) =>
                (y.level || 0) - (x.level || 0) ||
                (y.gameId || 0) - (x.gameId || 0),
            )[0]?.name || '',
      )
    } catch (e) {
      if (n !== serial.current) return
      setVersionMismatch(e.status === 412)
      if (e.status === 401) setAuth(true)
      else if (e.status === 412) {
        setWs(null)
        setAuth(false)
        setOffline(false)
      } else {
        setOffline(true)
        setNotice(e.message)
      }
    }
  }, [])
  useEffect(() => {
    if (agent) sessionStorage.setItem('zzz-active-agent', agent)
  }, [agent])
  useEffect(() => {
    refresh()
    const timer = setInterval(() => {
      if (!document.hidden) refresh()
    }, 5000)
    const focus = () => refresh()
    window.addEventListener('focus', focus)
    return () => {
      clearInterval(timer)
      window.removeEventListener('focus', focus)
    }
  }, [refresh])
  useEffect(() => {
    const cb = () => {
      setRoute(readRoute())
      window.scrollTo(0, 0)
    }
    window.addEventListener('hashchange', cb)
    return () => window.removeEventListener('hashchange', cb)
  }, [])
  function go(page, item = '') {
    setRoute({ page, item })
    location.hash = page + (item ? '/' + encodeURIComponent(item) : '')
    setNotice('')
    window.scrollTo(0, 0)
  }
  const syncBusy = ['同步战绩', '验证并继续同步', '重新获取验证'].includes(busy)
  const serverStage = ws?.account.syncStatus?.stage
  const progress = latestProgress || ws?.account.syncStatus
  useEffect(() => {
    if (
      !ws ||
      (!syncBusy && page !== 'accounts' && !syncing({ stage: serverStage }))
    )
      return
    let active = true,
      timer,
      lastStage = serverStage
    const ctl = new AbortController()
    async function poll() {
      let delay = syncBusy ? 450 : 2200
      try {
        const state = await api('roster_status', {}, ctl.signal)
        if (!active) return
        setProgress(state)
        if (syncing(state)) delay = 550
        else if (syncing({ stage: lastStage })) refresh()
        lastStage = state.stage
      } catch {}
      if (active) timer = setTimeout(poll, delay)
    }
    poll()
    return () => {
      active = false
      ctl.abort()
      clearTimeout(timer)
    }
  }, [ws?.profileId, syncBusy, page, serverStage, refresh])
  async function act(label, fn) {
    if (running.current) return
    running.current = true
    setBusy(label)
    setNotice('')
    try {
      const out = await fn()
      await refresh()
      return out
    } catch (e) {
      setNotice(e.message)
    } finally {
      running.current = false
      setBusy('')
    }
  }
  const props = {
    ws,
    item,
    progress,
    agent,
    setAgent,
    go,
    act,
    busy,
    notify: setNotice,
    refresh,
  }
  return (
    <div className="shell">
      <aside>
        <div className="brand">
          <span className="mark">
            <i />
          </span>
          <div>
            驱动盘研究室<small>DRIVE LAB</small>
          </div>
        </div>
        <nav>
          {nav.map(([k, v]) => (
            <button
              key={k}
              aria-current={page === k ? 'page' : undefined}
              className={page === k ? 'selected' : ''}
              onClick={() => go(k)}
            >
              <NavIcon name={k} />
              {v}
              {k === 'capture' && !!ws?.reviews.length && (
                <em>{ws.reviews.length}</em>
              )}
            </button>
          ))}
        </nav>
        <div className="connection">
          <i className={offline || versionMismatch ? 'bad' : ''} />
          <span>
            {versionMismatch ? '接口版本不一致' : offline ? '服务离线' : ws ? '本地服务已连接' : '正在连接'}
            <small>Web / MCP</small>
          </span>
        </div>
      </aside>
      <main>
        <header className="top">
          <span>
            绝区零 <i>/</i> {nav.find((v) => v[0] === page)?.[1]}
          </span>
          <span className="top-right">
            MCP <code>/mcp</code>
          </span>
        </header>
        <div className="content">
          {notice && (
            <div className="notice" role="alert">
              {notice}
              <button aria-label="关闭提示" onClick={() => setNotice('')}>
                ×
              </button>
            </div>
          )}
          {page !== 'accounts' && syncing(progress) && (
            <SyncProgress state={progress} />
          )}
          {page !== 'accounts' && ws?.account.syncAction && (
            <div className="notice">
              战绩同步正在等待本人验证。
              <button onClick={() => go('accounts')}>前往账号页</button>
            </div>
          )}
          {busy && !syncBusy && busy !== searchBusyLabel && (
            <div className="busy" role="status">
              {busy}…
            </div>
          )}
          {auth ? (
            <section className="panel">
              <h1>连接研究室</h1>
              <form
                onSubmit={(e) => {
                  e.preventDefault()
                  sessionStorage.setItem('zzz-token', token)
                  refresh()
                }}
              >
                <Field title="服务访问令牌">
                  <input
                    type="password"
                    value={token}
                    onChange={(e) => setToken(e.target.value)}
                  />
                </Field>
                <button className="primary">连接</button>
              </form>
            </section>
          ) : !ws ? (
            <section className="panel">
              <h1>{versionMismatch ? '网页与服务版本不一致' : offline ? '无法连接 Go 服务' : '正在读取本地库存'}</h1>
              {versionMismatch && <p>请从同一发布目录启动 Go 服务，再刷新此页。</p>}
              <button onClick={refresh}>重新连接</button>
            </section>
          ) : (
            <React.Fragment key={ws.profileId}>
              {page === 'analysis' && !item && <Analysis {...props} />}
              {item && (page === 'history' || page === 'analysis') &&
                <SavedReportPage key={page+'/'+item} page={page} {...props} />}
              {page === 'inventory' && <Inventory {...props} />}
              {page === 'agents' && <Agents {...props} />}
              {page === 'models' && <ModelCatalog key={item} ws={ws} initialName={item} />}
              {page === 'accounts' && <Accounts {...props} />}
              {page === 'capture' && <Capture {...props} />}
              {page === 'history' && !item && (
                <>
                  <div className="page-title">
                    <h1>计算记录</h1>
                  </div>
                  <div className="panel">
                    <div className="table-wrap">
                      <table>
                        <thead>
                          <tr>
                            <th>代理人</th>
                            <th>计算类型</th>
                            <th>时间</th>
                            <th>相对收益</th>
                            <th>操作</th>
                          </tr>
                        </thead>
                        <tbody>
                          {ws.history.map((h) => (
                            <tr key={h.id}>
                              <td>{h.agent}</td>
                              <td>{h.kind}</td>
                              <td>{new Date(h.at).toLocaleString()}</td>
                              <td>{pct(h.gainPct)}</td>
                              <td><div className="history-actions">
                                <button onClick={() => go('history', h.id)}>
                                  查看
                                </button>
                                {h.kind !== '旧版配装' && ws.agents.some(a => a.name === h.agent) &&
                                  <button onClick={() => go('analysis', h.id)}>继续测试</button>}
                              </div></td>
                            </tr>
                          ))}
                        </tbody>
                      </table>
                    </div>
                    {!ws.history.length && (
                      <p className="empty">
                        完成配装评估后，参数和结果会保存在这里。
                      </p>
                    )}
                  </div>
                </>
              )}
            </React.Fragment>
          )}
        </div>
      </main>
    </div>
  )
}
createRoot(document.getElementById('root')).render(<App />)
