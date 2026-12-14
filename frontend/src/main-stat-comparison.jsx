import React, { useState } from 'react'
import { Field, Panel, Select, num, pct, statText } from './shared'
import { fields, statDelta, statValue } from './phase-stats'

function defaultTarget(slot, actor, rows) {
  const preferred = {
    4: ['critical_rate', 'critical_damage'],
    5: ['penetration_radio', actor.element + '_damage_bonus'],
    6: [actor.specialty === 'armorer' ? 'defense_bonus' : 'attack_bonus', 'energy_regen'],
  }[slot]
  for (const key of preferred) {
    const row = rows.find(r => r.key === key)
    if (row) return row
  }
  return rows[0]
}

function MainStatDiff({ reference, target }) {
  const [phase, setPhase] = useState('panel')
  const [showSame, setShowSame] = useState(false)
  const before = reference[phase], after = target[phase]
  const changes = [...new Set([...Object.keys(before), ...Object.keys(after)])].map(key => ({
    key, from: before[key] ?? 0, to: after[key] ?? 0,
    delta: statDelta(key, (after[key] ?? 0) - (before[key] ?? 0)),
  })).filter(change => showSame || change.delta)
  return <>
    <div className="comparison-view">
      <div className="segmented" role="group" aria-label="主属性对比面板">
        {[['panel','局外面板'],['combat','局内面板']].map(([key,label]) =>
          <button type="button" key={key} aria-pressed={phase === key} onClick={() => setPhase(key)}>{label}</button>)}
      </div>
      <label className="check"><input type="checkbox" checked={showSame}
        onChange={e => setShowSame(e.target.checked)} />显示相同属性</label>
    </div>
    {changes.length ? <table className="main-stat-diff" aria-label="主属性替换前后">
      <thead><tr><th scope="col">{showSame ? '面板属性' : '变化属性'}</th><th scope="col">参照</th><th scope="col">对比</th><th scope="col">换主属性差值</th></tr></thead>
      <tbody>{changes.map(({key, from, to, delta}) => <tr key={key}>
        <th scope="row">{fields[key] || key}</th>
        <td>{statValue(key, from)}</td><td>{statValue(key, to)}</td><td>{delta || <span className="muted">相同</span>}</td>
      </tr>)}</tbody>
    </table> : <p className="hint">两种主属性在此面板上的数值相同。</p>}
  </>
}

export function MainStatComparisonPanel({ preview, stats, actor, simulatingRank, options, onCompare }) {
  const [targetKey, setTargetKey] = useState('')
  const {data, pending, error, retry} = preview
  const c = data?.mainStatComparison
  const reference = c?.rows?.find(r => r.key === c.reference)
  const choices = c?.rows?.filter(r => r.key !== c.reference) || []
  const target = choices.find(r => r.key === targetKey) || defaultTarget(c?.slot ?? options.slot, actor, choices)
  const label = row => statText({[row.key]:row.value}, stats)
  const item = row => [row.key, label(row) + (row.key === c.equipped ? '（实装）' : '')]
  const ready = reference && target && !error
  const party = data?.teammates?.length ? '队友 ' + data.teammates.map(name => name || '自定义队友').join('、') : '单人'
  const summary = error ? '预览失败' : pending ? '正在更新…' : ready
    ? <><b>{simulatingRank ? '模拟' : '战绩'} {data.rank} 影 · {party}</b> · {c.slot} 号位 · {label(reference)} → {label(target)} · <strong data-sign={Math.sign(target.relativeGain)}>{pct(target.relativeGain)}</strong></>
    : c?.note
  function changeReference(key) {
    if (target.key === key) setTargetKey(reference.key)
    onCompare({slot:c.slot, reference:key})
  }
  return <Panel collapsible className="main-stat-panel" title="主属性对比" side={<small>{summary}</small>}>
    <section aria-label="主属性收益预览" aria-busy={pending}>
      <div className="main-stat-toolbar">
        <div className="segmented" role="group" aria-label="对比槽位">
          {[4, 5, 6].map(slot => <button key={slot} type="button" aria-pressed={options.slot === slot}
            onClick={() => {
              if (options.slot === slot) return
              setTargetKey('')
              onCompare({slot})
            }}>{slot} 号位</button>)}
        </div>
        {ready && <span>{actor.shortName || actor.name} · {c.set} [{c.slot}] · {c.rarity} +{c.level}</span>}
      </div>
      {error && <p role="alert">{error} <button type="button" className="link" onClick={retry}>重试预览</button></p>}
      {!error && c?.note && <p className="hint">{c.note}</p>}
      {ready && <>
        <p className="hint">两边共用本次练度、配队、音擎和战斗条件。只换主属性，保留实装套装和副属性，不改库存或搜索条件。</p>
        <div className="main-stat-pair">
          <div>
            <Field title="参照主属性"><Select value={reference.key} items={c.rows.map(item)}
              disabled={pending} onChange={e => changeReference(e.target.value)} /></Field>
            <div>伤害期望 <strong>{num(reference.score)}</strong></div>
          </div>
          <div>
            <Field title="对比主属性"><Select value={target.key} items={choices.map(item)}
              disabled={pending} onChange={e => setTargetKey(e.target.value)} /></Field>
            <div>伤害期望 <strong>{num(target.score)}</strong></div>
          </div>
          <div className="main-stat-gain" role="status">
            <span>相对参照的伤害变化</span>
            <strong data-sign={Math.sign(target.relativeGain)}>{pct(target.relativeGain)}</strong>
            <span>{target.score > reference.score ? '+' : ''}{num(target.score - reference.score)}</span>
          </div>
        </div>
        {[reference, target].some(r => r.conflictsWithSub) &&
          <p className="main-stat-conflict">盘上已有{[reference, target].filter(r => r.conflictsWithSub).map(r => fields[r.key]).join('、')}副属性。为单独比较主属性，已保留该副属性。实物盘无法同时拥有这两条。</p>}
        <MainStatDiff reference={reference} target={target} />
        {!!data.warnings?.length && <details><summary>本次计算的假设与缺失项</summary>{data.warnings.map(w => <p key={w}>{w}</p>)}</details>}
      </>}
    </section>
  </Panel>
}
