import React from 'react'
import { EngineCard } from './engine-card'
import { fields, formatBonuses, statValue } from './phase-stats'
import { Artwork, DiscCard, shortName } from './records'

export function ReportEffects({ effects }) {
  if (!effects.length) return null
  return <div className="battle-effects">{effects.map((effect, i) =>
    <div key={i}><b>{effect.name}</b><span>{formatBonuses(effect.buff)}</span>
      {effect.condition && <small>{effect.condition}</small>}
    </div>)}</div>
}

export function SupportPanelInputs({ member }) {
  if (!member?.panelInputs?.length) return null
  return <dl className="support-panel-inputs">{member.panelInputs.map((p,i) =>
    <div key={p.name+i}><dt>{p.name}</dt><dd>
      {p.combat ? '局内' : '初始'}{fields[p.stat] || p.stat} <b>{statValue(p.stat,p.value)}</b>
      {p.step>0 && <> · {p.units}{p.maxUnits>0 && ' / '+p.maxUnits} 档</>}
      {p.step>0 && p.maxUnits>0 && <small>满档需要 {statValue(p.stat,(p.threshold || 0)+p.step*p.maxUnits)}</small>}
    </dd></div>
  )}</dl>
}

function TeammateCard({ input, member, identity, index, stats }) {
  const name = shortName(identity) || member?.name || input.name || '队友 '+(index+1)
  const rank = member?.rank ?? input.rankOverride ?? input.rank
  const potential = member?.potential ?? input.potential
  const mode = member?.mode || input.mode
  const training = [mode === 'max' ? '毕业模拟' : mode === 'imported' ? '战绩练度' : '自定义配置']
  if (rank != null) training.push((input.rankOverride != null ? '模拟影画 ' : '影画 ')+rank)
  if (potential != null) training.push((input.potential != null ? '模拟潜能 ' : '潜能 ')+potential+' 阶')
  else if (member?.maxPotential > 0) training.push('潜能未记录')

  const engine = member?.engine ?? input.engineOverride ?? (input.engine ? {name:input.engine, rank:input.engineRank} : null)
  const hasDiscs = Array.isArray(member?.discs)
  const sets = Object.entries(member?.sets || {}).sort(([a,n],[b,m]) => m-n || a.localeCompare(b,'zh-CN'))
  const activeSet = member ? member.set : input.set
  const setLabels = sets.map(([set, count]) => set+' ×'+count)
  if (activeSet && (member?.sets?.[activeSet] ?? 0) < 4) setLabels.push(activeSet+'（按四件套计算）')

  return <article className="report-teammate" aria-label={name}>
    <header>
      <div className="report-ally-portrait"><Artwork src={identity?.portrait || identity?.banner} eager alt="" fallback={<span>{name.slice(0,1)}</span>} /></div>
      <div><h3 title={member?.name || input.name}>{name}</h3><small>{training.join(' · ')}</small></div>
    </header>
    <dl>
      <div><dt>音擎</dt><dd>{engine?.name
        ? [engine.name, (engine.levelKnown || engine.level > 0) && 'Lv.'+engine.level, engine.rank > 0 && engine.rank+' 阶'].filter(Boolean).join(' · ')
        : engine ? '未装备' : '未记录'}</dd></div>
      <div><dt>驱动盘</dt><dd>{setLabels.join(' · ') || (hasDiscs || member?.sets ? '未装备' : '未记录')}</dd></div>
      {member?.outGameBuff && <div><dt>模拟局外补充</dt><dd>{formatBonuses(member.outGameBuff)}</dd></div>}
    </dl>
    <SupportPanelInputs member={member} />
    {member?.engine || hasDiscs ? <details className="team-snapshot"><summary>装备详情</summary>
      {member.engine && <EngineCard engine={member.engine} compact historical />}
      {hasDiscs && <div className="snapshot-discs">{member.discs.map((disc, n) =>
        <details key={n}><summary>{n+1} 号位 · {disc?.set || '空槽'}</summary>
          {disc && <DiscCard disc={disc} slot={n+1} stats={stats} plan={member.effectivePlan} />}
        </details>)}</div>}
    </details> : <small>此报告未保存装备明细。</small>}
  </article>
}

export function ReportTeam({ r, ws }) {
  const saved = r.teamLoadouts || []
  const team = r.input.team?.length ? r.input.team : saved.map(({name}) => ({name}))
  const effects = r.teamEffects ?? saved.flatMap(member => member.effects || [])
  return <section className="report-team" aria-label="本次配队">
    <header className="report-section-title"><h2>本次配队</h2>
      <small>{team.length ? '分析代理人 · '+r.input.agent : '单人计算'}</small>
    </header>
    {team.length > 0 && <div className="report-teammates">{team.map((input, index) => {
      const member = saved.find(m => m.name === input.name)
      const identity = ws.agents.find(a => a.name === input.name)
      return <TeammateCard key={input.name || index} {...{input, member, identity, index}} stats={ws.stats} />
    })}</div>}
    {effects.length > 0 && <details className="report-disclosure"><summary>队伍生效增益 · {effects.length} 项</summary>
      <ReportEffects effects={effects} />
    </details>}
  </section>
}
