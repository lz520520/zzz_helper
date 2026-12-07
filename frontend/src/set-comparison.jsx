import React, { useState } from 'react'
import { Field, Select, moves, num, pct } from './shared'
import { fields, formatBonuses, statDelta } from './phase-stats'

const tierName = n => n === 4 ? '四件套' : '两件套'

export function comparisonSummary({pieces, fixedSet, referenceSet, rows}) {
  const count = rows.filter(row => row.name !== fixedSet).length
  return [
    fixedSet ? '固定'+fixedSet+tierName(6-pieces) : '不固定搭配',
    tierName(pieces)+'可比 '+count+' 种',
    referenceSet && '参照'+referenceSet,
  ].filter(Boolean).join(' · ')
}

function effectText(estimate, tier) {
  const rule = estimate?.rule
  const part = rule?.['piece' + tier]
  const official = tier === 2 ? estimate?.description?.two : estimate?.description?.four
  const teamBuff = formatBonuses(part?.buff)
  const effects = [formatBonuses(part?.out_game), formatBonuses(part?.in_game), teamBuff && '队伍 '+teamBuff]
  for (const b of rule?.scoped || []) {
    if (b.pieces === tier) effects.push(b.moves.map(m=>moves[m] || m).join('、')+'伤害 +'+num(b.bonus*100)+'%')
  }
  for (const b of rule?.daze || []) {
    if (b.pieces === tier) effects.push(b.moves.map(m=>moves[m] || m).join('、')+'失衡值 +'+num(b.bonus*100)+'%')
  }
  // The four-piece description includes trigger conditions, duration, and thresholds.
  if (tier === 4) {
    if (official) return official
    for (const trigger of [rule?.fourTrigger, ...(rule?.additionalTriggers || [])].filter(Boolean)) {
      const attributes = formatBonuses(trigger.inGame)
      const scoped = trigger.bonus ? (trigger.moves || []).map(m=>moves[m] || m).join('、')+'伤害 +'+num(trigger.bonus*100)+'%' : ''
      effects.push([trigger.label,attributes,scoped].filter(Boolean).join(' · '))
    }
    for (const threshold of rule?.panelBonuses || []) {
      const stats = {initial_defense:'初始防御力达到',anomaly_mastery:'异常掌控达到',combat_anomaly_proficiency:'战斗异常精通达到',combat_critical_rate:'战斗暴击率达到',higher_initial_attack:'初始攻击力高于'}
      const value = threshold.stat === 'combat_critical_rate' ? num(threshold.atLeast*100)+'%' : num(threshold.atLeast)
      effects.push((stats[threshold.stat] || threshold.stat)+' '+value+' · '+formatBonuses(threshold.inGame))
    }
  }
  return effects.filter(Boolean).join(' · ') || official || '效果待收录'
}

function PanelDifference({ current, reference }) {
  if (!current || !reference) return '待估算'
  const changes = [...new Set([...Object.keys(current), ...Object.keys(reference)])].map(key => {
    const delta = (current[key] || 0) - (reference[key] || 0)
    return {key, delta, text:statDelta(key, delta)}
  }).filter(v => v.text)
  if (!changes.length) return '面板相同'
  return <ul className="comparison-deltas">{changes.map(v=><li key={v.key}>
    {fields[v.key] || v.key} <strong>{v.text}</strong>
  </li>)}</ul>
}

export function SetComparisonTable({ data, scene, onCompare }) {
  const [phase, setPhase] = useState('panel')
  const [showScore, setShowScore] = useState(false)
  const c = data.comparison
  const reference = c.rows.find(row => row.name === c.referenceSet)
  const estimates = new Map(data.sets.map(row => [row.name, row]))
  const fixedLabel = '固定'+tierName(6-c.pieces)
  const panelLabel = phase === 'panel' ? '局外面板差值' : '局内面板差值'
  const options = {pieces:c.pieces, fixedSet:c.fixedSet, referenceSet:c.referenceSet}
  return <div>
    <div className="comparison-controls">
      <div className="segmented" role="group" aria-label="比较套装件数">
        {[2,4].map(n=><button type="button" key={n} aria-pressed={c.pieces === n}
          onClick={()=>onCompare({pieces:n})}>比较{tierName(n)}</button>)}
      </div>
      <Field title={fixedLabel}><Select aria-label={fixedLabel} value={c.fixedSet}
        blank="不固定搭配" items={c.fixedChoices} onChange={e=>onCompare({...options, fixedSet:e.target.value})} /></Field>
      <Field title="参照套装"><Select aria-label="参照套装" value={c.referenceSet} disabled={!reference}
        blank={reference ? undefined : '暂无可用参照'} items={c.rows.filter(r=>r.name!==c.fixedSet).map(r=>[r.name,r.name+(r.equipped?'（当前装备）':'')])}
        onChange={e=>onCompare({...options,referenceSet:e.target.value})} /></Field>
    </div>
    <p className="hint">{data.agent}的「{scene}」场景沿用当前 {data.equippedSlots} 个槽位的主副词条、音擎和配队。
      {c.fixedSet ? '每行都启用'+c.fixedSet+tierName(6-c.pieces)+'。' : '每行只启用候选套装。'}
      {c.pieces===4 && '四件套包含自身两件效果。'}
    </p>
    {c.rows.length > 0 ? <>
      <div className="comparison-view">
        <div className="segmented" role="group" aria-label="比较面板">
          {['panel','combat'].map(k=><button type="button" key={k} aria-pressed={phase===k}
            onClick={()=>setPhase(k)}>{k==='panel'?'局外':'局内'}面板</button>)}
        </div>
        <label className="check"><input type="checkbox" checked={showScore}
          onChange={e=>setShowScore(e.target.checked)} />显示伤害期望差</label>
      </div>
      <table className="set-comparison-table" aria-label={tierName(c.pieces)+'属性对比'}>
        <thead><tr><th scope="col">候选{tierName(c.pieces)}</th><th scope="col">套装效果</th>
          <th scope="col">{panelLabel}</th>{showScore && <th scope="col" className="comparison-score">伤害期望差</th>}</tr></thead>
        <tbody>{c.rows.map(row=>{
          const isRef=row.name===c.referenceSet
          const estimate=estimates.get(row.name)
          return <tr key={row.name} data-reference={isRef || undefined}>
            <th scope="row">{row.name}{isRef && <small>参照</small>}</th>
            <td data-label="套装效果">
              {c.pieces===4 && <span className="set-tier-effect"><b>两件</b>{effectText(estimate,2)}</span>}
              <span className="set-tier-effect">{c.pieces===4 && <b>四件</b>}{effectText(estimate,c.pieces)}</span>
            </td>
            <td data-label={panelLabel}>{row.note || (isRef ? '参照面板' :
              <PanelDifference current={row[phase]} reference={reference?.[phase]} />)}</td>
            {showScore && <td data-label="伤害期望差" className="comparison-score">
              <strong>{row.relativeGain == null ? '待估算' : isRef ? '基准' : pct(row.relativeGain)}</strong>
              {row.score != null && <small>期望 {num(row.score)}</small>}
            </td>}
          </tr>
        })}</tbody>
      </table>
    </> : <p className="hint">在上方选择要比较的{tierName(c.pieces)}。</p>}
  </div>
}
