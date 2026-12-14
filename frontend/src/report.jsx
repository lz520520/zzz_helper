import React, { useState } from 'react'
import { Artwork, BasisNote, DiscCard, EffectiveAffixes, elements, panelFields, shortName, specialties, tint } from './records'
import { moves, num, pct, sources, triggerSources } from './shared'
import { searchBusyLabel, SearchProgress, useDiscCalculation } from './search-progress'
import { ReportScope } from './report-scope'
import { ReportEffects, ReportTeam } from './report-team'
import './report.css'

import { fields, flat, statValue, statDelta, formatBonuses } from './phase-stats'
const gameKeys = new Map(Object.entries(panelFields).map(([key, label]) => [label, key]))
function sheetProperties(r, actor, phase) {
  const snapshot = r.agent
  const fromRecord = ({ name, final }) => ({ key: gameKeys.get(name), label: name, recorded: final })
  const sharp = actor?.specialty === 'armorer' || r.critCap === 2
  const rupture = actor?.specialty === 'rupture'
  const standard = ['hp', sharp ? 'sharp_crit_damage' : 'attack', 'defense', 'impact', 'critical_rate', 'critical_damage',
    'anomaly_mastery', 'anomaly_proficiency', rupture ? 'sheer_force' : 'penetration_radio',
    sharp ? '锐能自动累积' : rupture ? '闪能自动累积' : 'energy_regen',
    ...(!rupture ? ['penetration'] : []), ...(actor?.element ? [actor.element+'_damage_bonus'] : [])]
  let rows
  if (snapshot?.panelStats?.length) {
    rows = snapshot.panelStats.map(fromRecord)
  } else {
    rows = standard.map((key) => {
      const label = panelFields[key] || key
      return fromRecord({name: label, final: snapshot?.panel?.[label]})
    })
    for (const [name, final] of Object.entries(snapshot?.panel || {})) {
      if (!rows.some((row) => row.label === name)) rows.push(fromRecord({name, final}))
    }
  }
  const simulated = new Set([...Object.keys(r.baseline[phase] || {}), ...Object.keys(r.alternative?.[phase] || {})])
  const onPanel = new Set(rows.map((row) => row.key))
  // The game substitutes specialty attributes such as sharp crit damage for ATK.
  // Off-element bonuses and combat modifiers still belong in the comparison.
  const modifiers = [...simulated].filter((key) => !onPanel.has(key) && (!panelFields[key] || key.endsWith('_damage_bonus')))
  return {rows, modifiers}
}

function CritThreshold({build, combat}) {
  if (!(build.fullCritPanel > 0)) return null
  const gap = build.fullCritPanel - (build.panel?.critical_rate || 0)
  const rates = build.actionCritRates || []
  const low = Math.min(...rates), high = Math.max(...rates)
  const varies = high-low > 1e-10
  return <small className="crit-threshold">
    局外{varies && '全程'}满暴线 {num(build.fullCritPanel*100)}% · {gap > 1e-10 ? '还差 '+num(gap*100)+' 个百分点' : '已满暴'}
    {combat && varies && <span>逐招 {num(low*100)}% – {num(high*100)}% · 面板按基础倍率加权</span>}
  </small>
}

function StatGrid({ rows, keys, values, original }) {
  return <dl className="sheet-stats">{(rows || keys.map((key) => ({key, label:fields[key] || key}))).map(({ key, label, recorded }) => {
    if (!key) return <div key={label} data-record-stat={label}><dt>{label}</dt>
      <dd>{recorded ?? '—'}</dd><small className="sheet-source" title="此属性未纳入换盘与战斗加成计算">{recorded == null ? '未保存战绩值' : '战绩参考'}</small></div>
    const value = values?.[key] ?? 0
    const delta = original && statDelta(key, value-(original[key] ?? 0))
    return <div key={key} data-stat={key}>
      <dt>{label}</dt><dd>{values ? statValue(key,value) : '—'}</dd>
      {delta && <small className="sheet-delta" title="相对原始配装">{delta}</small>}
    </div>
  })}</dl>
}

function BuildSheet({ r, ws, build, recommended, actor, phase, rows, modifiers }) {
  const title = recommended ? '推荐配装' : '原始配装'
  const snapshot = r.agent
  const sets = Object.entries(build.sets || {}).sort((a,b) => b[1]-a[1] || a[0].localeCompare(b[0],'zh-CN'))
  const badges = [elements[actor?.element], specialties[actor?.specialty],
    snapshot?.level ? 'Lv.'+snapshot.level : '', snapshot ? '影画 '+snapshot.rank : ''].filter(Boolean)
  return (
    <article className="build-sheet" data-build={recommended ? 'recommended' : 'original'} aria-label={title} style={tint(actor)}>
      <header className="sheet-header">
        <div className="sheet-character">
          <Artwork src={actor?.portrait || actor?.banner} eager alt="" fallback={<span>{r.input.agent.slice(0,1)}</span>} />
        </div>
        <div className="sheet-heading"><small>{shortName(actor) || r.input.agent}</small><h3>{title}</h3><span>{badges.join(' · ')}</span></div>
        <div className="sheet-score"><small>伤害期望</small><strong>{num(build.score)}</strong></div>
      </header>
      {snapshot?.engine && <div className="sheet-engine">
        <Artwork src={snapshot.engineIcon} /><span>音擎</span><b>{snapshot.engine}</b>
        <small>{[snapshot.engineLevel && 'Lv.'+snapshot.engineLevel, snapshot.engineRank && snapshot.engineRank+' 阶'].filter(Boolean).join(' · ')}</small>
      </div>}
      <div className="sheet-body">
        <div className="sheet-subhead"><h4>{phase === 'combat' ? '局内面板' : '局外面板'}</h4>
          <CritThreshold build={build} combat={phase === 'combat'} />
        </div>
        <StatGrid rows={rows} values={build[phase]} original={recommended ? r.baseline[phase] : null} />
        {phase==='combat' && build.summon && <details className="reaction-events">
          <summary>{build.summon.name} · 单次命中</summary>
          <p>攻击力 {num(build.summon.attack)} · 冲击力 {num(build.summon.impact)} · 异常精通 {num(build.summon.proficiency)}</p>
          <p>{build.summon.inheritedCritRate!=null ? '继承暴击率 '+num(build.summon.inheritedCritRate*100)+'% · 暴击伤害 '+num(build.summon.inheritedCritDamage*100)+'%' : '当前配队未解锁暴击属性继承'}</p>
          {build.summon.hits.map(h=><section key={h.technique+h.stage}><b>{h.technique} · {h.stage}</b><small>伤害基数 {num(h.baseDamage)}（攻击力 × {num(h.multiplier)}%）</small></section>)}
          <small>此处列出每次命中的基数。结算整场贡献还需要实际命中次数、增伤、暴击与目标减免。</small>
        </details>}
        {phase === 'combat' && !!build.reactionEvents?.length && <details className="reaction-events">
          <summary>异常事件折算</summary>
          {build.reactionEvents.map(event=><section key={event.name}>
            <b>{event.name}{event.count>1 && ' ×'+event.count}</b><small>{event.basis}</small>
            <div>{Object.entries(event.percent).map(([element,rate])=><span key={element}>{elements[element] || '单次'} {num(rate)}%</span>)}</div>
            {event.baseAdditional!=null && <small>精通附伤基数 {num(event.baseAdditional)}，尚未计入目标减免</small>}
            <small>{event.trigger}</small>
          </section>)}
        </details>}
        {!!modifiers.length && <div className="sheet-modifiers">
          <h4>{phase === 'combat' ? '局内加成与修正' : '其他属性加成'}</h4>
          <StatGrid keys={modifiers} values={build[phase]} original={recommended ? r.baseline[phase] : null} />
        </div>}
        <div className="sheet-subhead gear-title"><h4>驱动盘</h4>
          <div className="sheet-sets">{sets.map(([s,n]) => <span key={s}>{s} <b>×{n}</b></span>)}</div>
        </div>
        <EffectiveAffixes plan={snapshot?.effectivePlan} hits={build.effectiveHits} historical />
        <div className="sheet-discs">{Array.from({length:6}, (_,i) => {
          const id = build.slots[i], d = build.discs?.[i]
          const changed = r.alternative && r.alternative.slots[i] !== r.baseline.slots[i]
          const status = !r.alternative ? '' : changed ? (recommended ? '换入' : '换出') : '沿用'
          if (id && !d) return <div key={i} className="gear-card missing-disc"><small>{i+1} 号位</small><b>未保存词条快照</b><code>{id.slice(0,8)}</code></div>
          const icon = d && (d.icon || ws.discs.find((v) => v.set === d.set && v.icon)?.icon)
          return <DiscCard key={i} disc={d && {...d,icon}} slot={i+1} stats={ws.stats} status={status} plan={snapshot?.effectivePlan}
            owner={recommended && d && (d.unverified || d.owner && d.owner !== r.input.agent)} />
        })}</div>
      </div>
    </article>
  )
}

function BattleEffects({ r }) {
  const buffs = []
  if (Object.keys(r.input.outGameBuff || {}).length) buffs.push({name:'局外额外属性',buff:r.input.outGameBuff})
  if (Object.keys(r.input.buff || {}).length) buffs.push({name:'局内额外属性',buff:r.input.buff})
  return <div className="report-battle">
    <div className="battle-context"><b>战斗场景</b>
      <span>敌方基础防御 {num(r.input.monsterDefense || 60)} · {r.input.stun ? '失衡' : '未失衡'}</span>
    </div>
    <ReportEffects effects={buffs} />
  </div>
}

function GainCell({ gain, scale }) {
  if (!gain) return <td>—</td>
  return <td><strong>{pct(gain.gainPct)}</strong>
    <span className="gain-track" aria-hidden="true"><i style={{width: `${100 * Math.max(0, gain.gainPct) / scale}%`}} /></span>
  </td>
}

function NextRollGains({ r, stats, recalculate, busy }) {
  const original = new Map((r.rolls || []).map(g => [g.key, g]))
  const recommended = new Map((r.alternativeRolls || []).map(g => [g.key, g]))
  const keys = [...new Set([...recommended.keys(), ...original.keys()])]
  if (!keys.length && !r.alternative) return null
  const scale = Math.max(.01, ...[...original.values(), ...recommended.values()].map(g => g.gainPct))
  return <details className="report-disclosure" open={!!r.alternative}>
    <summary>下一条副词条收益 · {r.alternative ? '原始与推荐配装' : '原始配装'}</summary>
    <p className="scope-note">每次增加一条标准副词条，提升率相对于该套配装自身的伤害期望。{recommended.size > 0 && '按推荐配装收益从高到低排列。'}</p>
    {r.alternative && !recommended.size && <div className="old-pool-note">
      <p>这份旧报告未记录推荐配装的副词条收益。重算会按原条件使用当前库存与练度，另存一份报告。</p>
      <button disabled={!!busy} onClick={recalculate}>重算两套配装的收益</button>
    </div>}
    {keys.length > 0 && <table className={'roll-comparison'+(r.alternative ? ' with-recommendation' : '')} aria-label="下一条副词条收益">
      <thead><tr><th scope="col">副词条</th><th scope="col">原始配装</th>{r.alternative && <th scope="col">推荐配装</th>}</tr></thead>
      <tbody>{keys.map(key => {
        const def = stats.find(stat => stat.key === key)
        const roll = (recommended.get(key) || original.get(key)).roll
        return <tr key={key} data-stat={key}>
          <th scope="row">{def?.label || fields[key] || key} <small>+{statValue(key, roll)}</small></th>
          <GainCell gain={original.get(key)} scale={scale} />
          {r.alternative && <GainCell gain={recommended.get(key)} scale={scale} />}
        </tr>
      })}</tbody>
    </table>}
  </details>
}

function ReportBasis({ r, ws, recalculate, busy }) {
  const builds = [r.baseline, ...(r.alternative ? [r.alternative] : [])]
  const actionTotals = builds.map(build => (build.actionDamage || []).reduce((sum, damage) => sum + damage, 0))
  return <section className="report-methods">
    {(Object.keys(r.appliedSetTriggers || {}).length > 0 || r.input.engineStacks != null || r.engineConditions?.length > 0) &&
      <details className="report-disclosure"><summary>本次套装与音擎触发条件</summary>
        {Object.entries(r.appliedSetTriggers || {}).map(([name, value]) => {
          const basis = r.setTriggerBasis?.[name] || (Object.hasOwn(r.input.setTriggers || {}, name) ? {source:'input'} : undefined)
          const amount = ws.setTriggers?.[name]?.max > 1 ? '平均 '+num(value)+' 层' : '伤害覆盖率 '+num(value*100)+'%'
          return <p key={name}>{name} · {basis?.source === 'unknown' ? '尚未估算' : amount}
            {'　'}<small>{[basis?.source !== 'unknown' && (triggerSources[basis?.source] || '历史记录未注明来源'), basis?.reason || ws.setTriggers?.[name]?.label].filter(Boolean).join(' · ')}</small></p>
        })}
        {r.input.engineStacks != null && <p>{r.agent.engine} · {r.input.engineStacks} 层　<small>{[triggerSources[r.engineStackBasis?.source] || '历史记录未注明来源',r.engineStackBasis?.reason].filter(Boolean).join(' · ')}</small></p>}
        {r.engineConditions?.map(t=><p key={t.name}>{t.name} · {t.source==='unknown' || t.source==='ineligible' ? triggerSources[t.source] :
          t.max===1 && !t.discrete ? num(t.value*100)+'%' : num(t.value)+' 层'}　<small>{[t.label,triggerSources[t.source],t.reason].filter(Boolean).join(' · ')}</small></p>)}
      </details>}
    <NextRollGains r={r} stats={ws.stats} recalculate={recalculate} busy={busy} />
    {r.discFree && <details className="report-disclosure"><summary>无盘基线</summary><BasisNote basis={r.discFree} />
      <StatGrid keys={Object.keys(r.discFree.panel || {})} values={r.discFree.panel} /></details>}
    {r.weights && <details className="report-disclosure"><summary>招式占比依据 · {[r.weights.forReference || r.weights.reference, sources[r.weights.source] || '未标注'].filter(Boolean).join(' · ')}</summary>
      {r.baseline.moveShares ? <table className={'roll-comparison'+(r.alternative?.moveShares ? ' with-recommendation' : '')} aria-label="招式伤害构成"><thead>
        <tr><th>招式</th><th>{r.weights.sequence?'基础倍率占比':'基础伤害占比'}</th><th>原始配装</th>{r.alternative?.moveShares && <th>推荐配装</th>}</tr>
      </thead><tbody>{Object.entries(r.weights.shares || {}).filter(([,v])=>v>0).map(([key, v])=><tr key={key}>
        <th scope="row">{moves[key] || key}</th><td>{num(v*100)}%</td>
        {[r.baseline, ...(r.alternative?.moveShares ? [r.alternative] : [])].map((build,i)=><td key={i}>
          {num((build.moveShares[key] || 0)*100)}%
          {build.moveBonuses?.[key] && <small className="move-bonuses">{formatBonuses(build.moveBonuses[key])}</small>}
        </td>)}</tr>)}</tbody></table>
        : <p>{Object.entries(r.weights.shares || {}).filter(([,v])=>v>0).map(([s,v])=>(moves[s] || s)+' '+num(v*100)+'%').join('　')}</p>}
      {r.weights.sequence && <div className="action-breakdown"><table aria-label="所选手法逐段伤害"><thead><tr>
        <th>招式与分段</th><th>倍率 × 次数</th><th>基础倍率占比</th><th>原始伤害</th>{r.alternative && <th>推荐伤害</th>}
      </tr></thead><tbody>{r.weights.sequence.steps.map((s,i)=><tr key={i}>
        <th scope="row">{s.technique} · {s.stage}<small>{elements[s.element]} · Lv.{s.level}</small>
          {Object.entries(r.weights.windowSteps || {}).map(([key, levels])=>levels[i]>0 &&
            <small key={key}>{key}{levels[i]>1 && ' ×'+levels[i]}</small>)}</th>
        <td>{num(s.damage)}% × {s.count}{s.scaleStat && <small>取{fields[s.scaleStat] || s.scaleStat}</small>}</td><td>{num(s.share*100)}%</td>
        {builds.map((b,j)=><td key={j}>{b.actionDamage?.[i]==null ? '—' : num(b.actionDamage[i])}
          {b.actionDamage?.[i]!=null && actionTotals[j]>0 && <small>占本段 {num(100*b.actionDamage[i]/actionTotals[j])}%
            {b.actionCritRates?.[i]!=null && ' · 暴击率 '+num(100*b.actionCritRates[i])+'%'}</small>}
          {b.storedDamage?.[i]>0 && <small>含烬灭 {num(b.storedDamage[i])}</small>}
          {b.actionBonuses?.[i] && formatBonuses(b.actionBonuses[i]) && <small className="move-bonuses">{formatBonuses(b.actionBonuses[i])}</small>}
        </td>)}
      </tr>)}</tbody></table></div>}
      {r.weights.reason && <small>{r.weights.reason}</small>}</details>}
  </section>
}

export function editableReportInput(result) {
  const input = {...result.input}
  // Reports include the resolved stack count, even when the calculation followed the model.
  if (result.engineStackBasis && result.engineStackBasis.source !== 'input') delete input.engineStacks
  return input
}

export function ReportView({ result: r, ws, go, act, busy }) {
  const search = useDiscCalculation()
  const [phase,setPhase] = useState('panel')
  const [side,setSide] = useState('recommended')
  if (!r) return null
  const actor = r.agent || ws.agents.find((a) => a.name===r.input.agent)
  const canRefreshAffixes = !r.agent?.effectivePlan && ws.agents.some(a => a.name === r.input.agent && a.effectivePlan)
  const {rows, modifiers} = sheetProperties(r,actor,phase)
  const changed = r.alternative ? r.alternative.slots.flatMap((id,i) => id!==r.baseline.slots[i] ? [i+1] : []) : []
  const searchReport = !!(r.pool || r.candidates || (r.alternative && !r.input.candidate))
  const recalculate = () => act(searchReport ? searchBusyLabel : '重算配装报告', async () => {
    try {
      const next = await search.run(searchReport, editableReportInput(r))
      go('history', next.reportId)
    } catch (err) {
      if (err.name !== 'AbortError') throw err
    }
  })
  return <div className="build-report">
    <header className="report-intro">
      <div><small>{r.weights?.scenario || r.input.scenario || '默认场景'}</small>
        <h2>{r.input.agent} · {r.alternative ? '配装对照' : '配装评估'}</h2>
        {r.alternative && <p>{changed.length ? '更换 '+changed.join('、')+' 号位' : '推荐沿用当前六盘'}</p>}
      </div>
      <div className="report-gain"><small>{r.alternative ? '相对原始配装' : '当前伤害期望'}</small>
        <strong className={r.alternative && r.gainPct < 0 ? 'negative' : ''}>{r.alternative ? pct(r.gainPct) : num(r.baseline.score)}</strong></div>
    </header>
    <ReportTeam r={r} ws={ws} />
    {r.warnings?.map((w) => <p className="record-warning" key={w}>{w}</p>)}
    {searchReport && <ReportScope report={r} stats={ws.stats} busy={busy} recalculate={recalculate} />}
    <SearchProgress progress={search.progress} cancel={search.cancel} />
    {!searchReport && r.input.candidate && <p className="report-single">单盘替换评估 · 仅比较选定实例与原配装同槽位的盘</p>}
    <section aria-label="配装与属性对照" className="report-comparison">
      <div className="report-controls">
        <div role="group" aria-label="面板场景" className="report-switch">
          <button aria-pressed={phase==='panel'} onClick={() => setPhase('panel')}>局外面板</button>
          <button aria-pressed={phase==='combat'} onClick={() => setPhase('combat')}>局内面板</button>
        </div>
        {canRefreshAffixes && <button className="quiet" disabled={!!busy} onClick={recalculate}
          title="按原条件使用当前库存和米游社方案，生成一份新报告">按当前词条方案重算</button>}
      </div>
      {phase === 'combat' && <BattleEffects r={r} />}
      {phase === 'panel' && Object.keys(r.input.outGameBuff || {}).length>0 &&
        <p className="party-resonance">局外额外属性　{formatBonuses(r.input.outGameBuff)}</p>}
      {r.alternative && <div role="group" aria-label="查看配装" className="mobile-build-switch report-switch">
        <button aria-pressed={side==='original'} onClick={() => setSide('original')}>原始配装</button>
        <button aria-pressed={side==='recommended'} onClick={() => setSide('recommended')}>推荐配装</button>
      </div>}
      <div className={'sheet-pair'+(r.alternative ? '' : ' single')} data-side={side}>
        <BuildSheet {...{r,ws,actor,phase,rows,modifiers}} build={r.baseline} />
        {r.alternative && <BuildSheet {...{r,ws,actor,phase,rows,modifiers}} build={r.alternative} recommended />}
      </div>
    </section>
    <ReportBasis {...{r, ws, recalculate, busy}} />
  </div>
}
