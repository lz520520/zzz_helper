import React, { useEffect, useMemo, useState } from 'react'
import { api, Field, Select } from './shared'
import { Artwork } from './records'
import { artworkPath } from './artwork'
import './model-catalog.css'

const kinds = { agent: '代理人', set: '驱动盘套装', engine: '音擎' }
const statuses = { modeled: '已建模', partial: '部分建模', unmodeled: '待建模' }
const maxLevel = { agent: 60, set: 15, engine: 60 }

function withInventory(entries, ws) {
  const groups = { agent: new Map(), set: new Map(), engine: new Map() }
  const rows = []
  function add(entry) {
    const row = { ...entry, owned: 0, maxed: 0 }
    const index = groups[row.kind]
    for (const name of [row.name, ...(row.aliases || [])]) index.set(name, row)
    rows.push(row)
    return row
  }
  for (const entry of entries) add(entry)
  function count(kind, name, level, icon, shortName) {
    if (!name) return
    const row = groups[kind].get(name) || add({ kind, name, status: 'unmodeled' })
    row.owned++
    if (level === maxLevel[kind]) row.maxed++
    if (!row.icon && icon) row.icon = artworkPath(icon)
    if (shortName) row.shortName = shortName
  }
  for (const a of ws.agents || []) {
    count('agent', a.name, a.level, a.portrait, a.shortName)
    count('engine', a.engine, a.engineLevel, a.engineIcon)
  }
  for (const disc of ws.discs || []) count('set', disc.set, disc.level, disc.icon)
  return rows.sort((a, b) => a.name.localeCompare(b.name, 'zh-CN'))
}

function Source({ text }) {
  const url = text.match(/https?:\/\/[^\s]+/)?.[0]
  return url
    ? <a href={url} target="_blank" rel="noreferrer">{text.replace(url, '').trim() || '查看规则出处'} ↗</a>
    : text
}

function ModelCard({ row }) {
  const { kind, name, status, covered = [], gaps = [] } = row
  const unit = kind === 'engine' ? '件' : kind === 'set' ? '张' : '位'
  const referenceLabel = kind === 'agent' ? '参考手法' : '四件套触发'
  const preview = row.reference ? referenceLabel + ' · ' + row.reference : covered.join(' · ')
  return (
    <details className="model-card">
      <summary className={row.icon ? 'with-art' : undefined}>
        {row.icon && <span className="model-art" aria-hidden="true"><Artwork src={row.icon} /></span>}
        <span className="model-name">{name}</span>
        <span className={'model-status ' + status}>{statuses[status]}</span>
        <span className="model-chevron" aria-hidden="true">›</span>
        <span className={'model-preview' + (gaps.length ? ' has-gap' : '')}>
          {gaps.length ? '待补 · ' + gaps.join('、') : preview || '当前账号已收录，项目尚无通用规则'}
        </span>
      </summary>
      <dl>
        {covered.length > 0 && <><dt>已覆盖</dt><dd>{covered.join('、')}</dd></>}
        {row.references?.length > 0 ? <><dt>{referenceLabel}</dt><dd>{row.references.join('、')}</dd></>
          : gaps.length > 0 && row.reference && <><dt>{referenceLabel}</dt><dd>{row.reference}</dd></>}
        {!!row.setLinks?.length && <><dt>手法关联套装</dt><dd>{row.setLinks.join('、')}</dd></>}
        {!!row.engineLinks?.length && <><dt>手法关联音擎</dt><dd>{row.engineLinks.join('、')}</dd></>}
        {!!row.supportLinks?.length && <><dt>作为队友时</dt><dd>{row.supportLinks.join('、')}</dd></>}
        {Object.entries(row.rankNotes || {}).map(([rank,note])=><React.Fragment key={rank}>
          <dt>影画 {rank}</dt><dd>{note}</dd>
        </React.Fragment>)}
        {row.source && <><dt>规则出处</dt><dd><Source text={row.source} /></dd></>}
        <dt>当前账号</dt>
        <dd>{row.owned ? `已收录 ${row.owned} ${unit}，其中 ${maxLevel[kind]} 级 ${row.maxed} ${unit}` : '尚无持有记录'}</dd>
      </dl>
    </details>
  )
}

export function ModelCatalog({ ws, initialName }) {
  const [entries, setEntries] = useState(null)
  const [error, setError] = useState('')
  const [attempt, retry] = useState(0)
  const [kind, setKind] = useState('agent')
  const [scope, setScope] = useState('all')
  const [status, setStatus] = useState('all')
  const [query, setQuery] = useState(initialName || '')

  useEffect(() => {
    const request = new AbortController()
    setError('')
    api('model_catalog', {}, request.signal)
      .then(result => { if (!request.signal.aborted) setEntries(result) })
      .catch(err => { if (!request.signal.aborted) setError(err.message) })
    return () => request.abort()
  }, [attempt])

  const rows = useMemo(() => entries ? withInventory(entries, ws) : [], [entries, ws.agents, ws.discs])
  const inScope = rows.filter(r => scope === 'all' || (scope === 'owned' ? r.owned : r.maxed) > 0)
  const term = query.trim().toLocaleLowerCase()
  const matches = inScope.filter(r => r.kind === kind && [r.name, r.shortName || '', ...(r.aliases || [])].some(n => n.toLocaleLowerCase().includes(term)))
  const visible = matches.filter(r => status === 'all' || r.status === status)
  return (
    <section className="model-catalog">
      <div className="page-title"><h1>建模状态</h1></div>
      <p className="hint">查看当前程序加载的通用规则与已知缺口。参考手法、平均层数和伤害覆盖率按场景估算。</p>
      {error ? <div className="panel" role="alert">{error} <button onClick={() => retry(n => n + 1)}>重新读取</button></div>
        : !entries ? <p role="status">正在读取模型目录…</p> : <>
          <div className="panel model-filters">
            <div className="model-kinds" role="group" aria-label="模型类型">
              {Object.entries(kinds).map(([key, label]) => (
                <button key={key} aria-pressed={kind === key} onClick={() => {
                  if (key !== kind) { setKind(key); setQuery(''); setStatus('all') }
                }}>
                  {label} <span>{inScope.filter(r => r.kind === key).length}</span>
                </button>
              ))}
            </div>
            <Field title="名称或别名"><input type="search" value={query} placeholder={'搜索' + kinds[kind]} onChange={e => setQuery(e.target.value)} /></Field>
            <Field title="查看范围"><Select value={scope} onChange={e => setScope(e.target.value)}
              items={[['all', '项目和当前账号'], ['owned', '当前账号已收录'], ['maxed', '当前账号 · ' + maxLevel[kind] + ' 级']]} /></Field>
          </div>
          <div className="model-status-filters" role="group" aria-label="按建模状态筛选">
            {Object.entries({ all: '全部', ...statuses }).map(([key, label]) => (
              <button key={key} aria-pressed={status === key} onClick={() => setStatus(key)}>
                {label} <span>{key === 'all' ? matches.length : matches.filter(r => r.status === key).length}</span>
              </button>
            ))}
          </div>
          <div className="model-list">
            {visible.map(r => <ModelCard key={r.kind + r.name} row={r} />)}
          </div>
          {!visible.length && <p className="panel empty">没有符合这些条件的{kinds[kind]}。</p>}
        </>}
    </section>
  )
}
