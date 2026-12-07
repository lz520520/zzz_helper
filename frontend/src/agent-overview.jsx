import React, { useEffect, useState } from 'react'
import { api } from './shared'
import { Artwork, BasisNote, Rank, StatValue, elements, panelFields, shortName, specialties, tint } from './records'

function useAgentRead(operation, agent, version = '') {
  const name = agent?.name
  const [attempt, setAttempt] = useState(0)
  const [response, setResponse] = useState(null)
  const key = JSON.stringify([name, agent?.updated, version, attempt])
  useEffect(() => {
    if (!name) return
    const controller = new AbortController()
    function finish(result) {
      if (!controller.signal.aborted) setResponse({ key, ...result })
    }
    api(operation, { name }, controller.signal).then(
      data => finish({ data }),
      error => finish({ error: error.message }),
    )
    return () => controller.abort()
  }, [operation, name, key])
  const current = response?.key === key ? response : null
  return { data: current?.data, error: current?.error, retry: () => setAttempt(n => n + 1) }
}

export function useAgentOverview(agent, rules) {
  const record = useAgentRead('agent_read', agent)
  const basis = useAgentRead('agent_basis', agent, rules.map(r => r.updated).join('|'))
  return { record, basis }
}

function baselineRows(recordRows, recordedFinal, panel) {
  const rows = new Map(recordRows.map(({ name }) => [name, { name }]))
  for (const [key, name] of Object.entries(panelFields)) {
    if (Object.hasOwn(panel, key) || Object.hasOwn(recordedFinal, key)) {
      // The calculation omits zeros from its JSON representation.
      rows.set(name, { name, key, value: panel[key] ?? 0 })
    }
  }
  return [...rows.values()]
}

function PanelValues({ current, record, basis, agent, stats }) {
  const selected = current ? record : basis
  if (selected.error) {
    return <div className="notice" role="alert">
      {selected.error}<button type="button" onClick={selected.retry}>重试读取</button>
    </div>
  }
  if (!selected.data || (!record.data && !record.error)) {
    return <p className="hint" role="status">{current ? '正在读取当前战绩…' : '正在读取无盘基线…'}</p>
  }

  const detail = record.data || agent
  const rows = detail.panelStats?.length ? detail.panelStats
    : Object.entries(detail.panel || {}).map(([name, final]) => ({ name, final }))
  if (current) {
    if (!rows.length) return <p className="empty">暂无同步战绩</p>
    return <div className="stat-matrix">
      {rows.map(s => (
        <div key={s.name}>
          <span>{s.name}</span>
          <div>
            {!!parseFloat(String(s.add).replace('−', '-')) && (
              <small title={`基础 ${s.base}，加成 ${s.add}`}>
                {s.base} <em>{/^[+−-]/.test(s.add) ? s.add : '+' + s.add}</em>
              </small>
            )}
            <strong>{s.final}</strong>
          </div>
        </div>
      ))}
    </div>
  }
  return <>
    {basis.data.source !== 'missing' && <div className="stat-matrix">
      {baselineRows(rows, detail.recorded?.final || {}, basis.data.panel).map(({ name, key, value }) => (
        <div key={name}>
          <span>{name}</span>
          {value == null ? <strong className="stat-unavailable">暂无基线</strong> :
            <strong><StatValue value={value} stat={key} defs={stats} /></strong>}
        </div>
      ))}
    </div>}
    <BasisNote basis={basis.data} />
  </>
}

export function PotentialBadge({ agent, compact = false }) {
  const stage = agent.potential
  const max = agent.potentialMax
  if (stage == null && compact && !max) return null
  const level = max > 0 ? `${stage}/${max} 阶` : `${stage} 阶`
  const label = stage > 0 ? `潜能已激活 · ${level}` : stage === 0 ? '潜能未觉醒'
    : max === 0 ? '暂无潜能系统' : '潜能未记录'
  const short = stage > 0 ? `潜能 ${stage}` : stage === 0 ? '未觉醒' : '未记录'
  return <span className={'potential-badge' + (stage > 0 ? ' active' : '')}
    title={label} aria-label={label}>{compact ? short : label}</span>
}

export function AgentOverview({ agent, overview, stats, nameHeading: NameHeading = 'h2' }) {
  const [mode, setMode] = useState('record')
  const current = mode === 'record'
  const name = shortName(agent)
  return (
    <div className="dossier" style={tint(agent)}>
      <div className="agent-cover">
        <Artwork src={agent.banner || agent.portrait} alt={name + '立绘'} className="cover-art" eager
          fallback={<span className="cover-letter">{name.slice(0, 1)}</span>} />
        <div className="cover-rank"><Rank value={agent.rarity} /></div>
        <div className="cover-info">
          {agent.faction && <small>{agent.faction}</small>}
          <NameHeading>{name}</NameHeading>
          <div className="tags">
            <b>Lv.{agent.level || '—'}</b>
            {agent.element && <span>{elements[agent.element] || agent.element}</span>}
            {agent.specialty && <span>{specialties[agent.specialty] || agent.specialty}</span>}
            <span>影画 {agent.rank}</span>
            <PotentialBadge agent={agent} />
          </div>
        </div>
      </div>
      <section className="agent-panel" aria-label="属性面板">
        <div className="panel-head">
          <h2>属性面板</h2>
          <div className="segmented" role="group" aria-label="属性数据来源">
            <button type="button" aria-pressed={current} onClick={() => setMode('record')}>当前战绩</button>
            <button type="button" aria-pressed={!current} onClick={() => setMode('base')}>无盘基线</button>
          </div>
        </div>
        <PanelValues current={current} {...overview} agent={agent} stats={stats} />
      </section>
    </div>
  )
}
