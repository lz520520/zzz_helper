import React from 'react'
import { Artwork, specialties } from './records'
import { formatBonuses } from './phase-stats'
import { moves } from './shared'
import { elements } from './records'

export function agentEngine(a) {
  return {name:a.engine, level:a.engineLevel, rank:a.engineRank, rarity:a.engineRarity, icon:a.engineIcon,
    specialty:a.engineDetail?.specialty, detail:a.engineDetail}
}

export function EngineCard({ engine: w, rules, compact = false, historical = false }) {
  const entry=rules?.find(r=>r.name===w?.name)
  const rule=entry?.stars?.find(r=>r.rank===w.rank)
  const detail=w?.detail, specialty=specialties[detail?.specialty || w?.specialty || entry?.specialty]
  const groups=[['局外属性（Lv.'+w?.level+'）',w?.attributes || (w?.level===60 ? rule?.outGame : null)],['特性匹配时的局外被动',rule?.passiveOutGame],['装备者局内效果',rule?.inGame],['队伍加成',rule?.buff],[rule?.trigger,rule?.triggeredBuff]]
    .map(([label,v])=>[label,formatBonuses(v)]).filter(([,v])=>v)
  return <section className={'engine-card'+(compact ? ' compact' : '')} aria-label="音擎详情">
    <div className="engine"><Artwork src={w?.icon} alt="" fallback={<span className="engine-fallback">◇</span>} />
      <div><small>音擎{specialty && ' / '+specialty}</small><h3>{w?.name || '未装备音擎'}</h3>
        {w?.name && <span>{[w.rarity && w.rarity+' 级',w.level && 'Lv.'+w.level,w.rank && w.rank+' 阶'].filter(Boolean).join(' · ')}</span>}
      </div>
    </div>
    {w?.name && <div className="engine-spec">
      {!!(detail?.main?.length || detail?.advanced?.length) && <dl>
        {[['基础',detail.main],['进阶',detail.advanced]].flatMap(([label,stats])=>(stats || []).map((p,i)=>
          <div key={label+i}><dt>{label} · {p.name}</dt><dd>{p.value}</dd></div>))}
      </dl>}
      {detail?.description && <details open={!compact} className="engine-passive"><summary>{detail.title || '音擎被动'}</summary><p>{detail.description}</p></details>}
      {!!groups.length && <div className="engine-rules">{groups.map(([label,v])=><div key={label}><small>{label} · 计算规则</small><span>{v}</span></div>)}</div>}
      {!!entry?.conditions?.length && <details className="engine-passive"><summary>{w.rank || 1} 阶被动与触发条件</summary>
        {entry.conditions.map(c=><section key={c.key}><b>{c.key}</b><p>{c.label}</p>
          {c.bonuses.map((b,i)=><p key={i}>{b.team?'全队':'自身'}{b.elements?.length ? ' · '+b.elements.map(e=>elements[e] || e).join('、') : ''}
            {b.moves?.length ? ' · '+b.moves.map(m=>moves[m] || m).join('、') : ''}{b.atStacks ? ' · '+b.atStacks+' 层时' : ''}
            {b.minAP ? ' · 异常精通 ≥ '+b.minAP : ''}　{formatBonuses(Object.fromEntries(Object.entries(b.stats).map(([k,v])=>[k,v[Math.min(v.length-1,(w.rank||1)-1)]])))}</p>)}
        </section>)}
      </details>}
      {!detail?.description && !entry?.conditions?.length && <small className="hint">{historical ? '此报告未保存音擎被动原文。' : '当前缓存缺少此阶段的被动原文，可在米游社账号页刷新战绩。'}</small>}
    </div>}
  </section>
}
