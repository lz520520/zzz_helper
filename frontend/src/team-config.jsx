import React, { useEffect, useState } from 'react'
import { api, Field, Panel, Select, statText, substatOrder, triggerSources } from './shared'
import { Artwork, DiscAttributes, EffectiveAffixes, shortName } from './records'
import { SearchField } from './search-field'
import { agentEngine, EngineCard } from './engine-card'
import { BonusField, flat, formatBonuses } from './phase-stats'
import { SupportPanelInputs } from './report-team'
import { CombatWindows } from './combat-windows'

export function AgentPicker({ agents, value, onChange, label, optional = false }) {
  return <SearchField label={label} value={value} onChange={onChange} restrict
    options={agents.map(a=>({value:a.name, alias:shortName(a)}))}
    emptyLabel={optional ? '不选队友' : undefined} placeholder="输入代理人名称" />
}

export function useTeamPreview(revision,options) {
  const [preview,setPreview]=useState(null)
  const [attempt,setAttempt]=useState(0)
  const {agent,team}=options
  const request=JSON.stringify(options)
  const loadout=JSON.stringify([agent,team.map(t=>[t.name,t.engineOverride,t.discOverrides,t.set])])
  useEffect(()=>{
    if (!agent || !team.some(t=>t.name)) {setPreview(null);return}
    const ctl=new AbortController()
    api('team_preview',JSON.parse(request),ctl.signal).then(data=>{
      if (!ctl.signal.aborted) setPreview({request,revision,loadout,...data})
    }).catch(err=>{
      if (!ctl.signal.aborted) setPreview({request,revision,loadout,error:err.message})
    })
    return ()=>ctl.abort()
  },[request,revision,loadout,attempt])
  if (!preview || preview.revision!==revision || preview.loadout!==loadout) return null
  if (preview.request!==request) return preview.error ? null : {...preview,pending:true}
  return preview.error ? {...preview,retry:()=>setAttempt(n=>n+1)} : preview
}

const slots=[1,2,3,4,5,6]
const engineKey=w=>w.name+'|'+(w.level || 0)
function engineChoices(ws,ally) {
  const items=new Map()
  for (const a of [ally,...ws.agents]) {
    if (!a.engine) continue
    const w=agentEngine(a), key=engineKey(w)
    if (!items.has(key)) items.set(key,{engine:w,value:key,label:w.name+(w.level ? ' · Lv.'+w.level : ''),alias:shortName(a)})
  }
  for (const r of ws.engineRules || []) {
    const w={name:r.name,level:60,rank:r.stars?.[0]?.rank || 1}
    if (!items.has(engineKey(w))) items.set(engineKey(w),{engine:w,value:engineKey(w),label:r.name+' · Lv.60',alias:'计算目录'})
  }
  return [...items.values()]
}

function Teammate({ t, ally, ws, preview, member, include, update, team }) {
  const [slot,selectSlot]=useState(0)
  const worn=n=>ws.discs.find(d=>d.owner===ally.name && d.slot===n)
  const overrides=t.discOverrides || []
  const discAt=n=>{
    if (member) return member.discs[n-1]
    const swap=overrides.find(v=>v.slot===n)
    return swap ? ws.discs.find(d=>d.id===swap.id) : worn(n)
  }
  const engine=member?.engine || (t.engineOverride ?? agentEngine(ally))
  const engineRule=ws.engineRules?.find(w=>w.name===engine.name)?.stars?.find(r=>r.rank===engine.rank)
  const choices=engineChoices(ws,ally)
  function setDisc(value) {
    const next=overrides.filter(v=>v.slot!==slot)
    if (value!=='follow') next.push({slot,id:value==='off' ? '' : value})
    update({...t,discOverrides:next,set:''})
  }
  function eligible(d) {
    if (d.slot!==slot || d.unknown?.length) return false
    if (team.some(v=>v.name!==ally.name && v.discOverrides?.some(s=>s.id===d.id))) return false
    const released=team.find(other=>other.name===d.owner)?.discOverrides?.some(s=>s.slot===slot && s.id!==d.id)
    return include || d.owner===ally.name || !d.unverified && (!d.owner || released)
  }
  const swap=overrides.find(v=>v.slot===slot), selected=slot ? discAt(slot) : null
  return <div className="support-gear">
    <div className="support-training-fields">
      <Field title="队友练度"><Select aria-label={ally.name+'练度'} value={t.mode || 'imported'}
        onChange={e=>update({...t,mode:e.target.value})} items={[
          ['imported','跟随战绩练度'],['max','模拟满练度 · 60 级、核心 F、招式满级'],
        ]}/></Field>
      <Field title="队友影画"><Select aria-label={ally.name+'影画'} value={t.rankOverride ?? ''}
        blank={t.mode ? '跟随战绩 · 影画 '+ally.rank : '按自定义配置 · 影画 '+(t.rank ?? 0)}
        items={Array.from({length:7},(_,rank)=>[rank,'影画 '+rank])}
        onChange={e=>update({...t,rankOverride:e.target.value==='' ? undefined : Number(e.target.value)})} /></Field>
    </div>
    {member?.maxPotential>0 && <Field title="潜能影像"><Select value={t.potential ?? ''} blank={ally.potential==null?'战绩未记录 · 按未觉醒':'跟随战绩 · '+ally.potential+' 阶'}
      items={Array.from({length:member.maxPotential+1},(_,i)=>[i,i===0?'未觉醒':i+' 阶'])} onChange={e=>update({...t,potential:e.target.value===''?undefined:Number(e.target.value)})}/></Field>}
    <CombatWindows rules={member?.combatWindows} config={t} change={update} />
    <EngineCard engine={engine} rules={ws.engineRules} compact />
    <details className="gear-edit"><summary>更换音擎{t.engineOverride && ' · 已模拟'}</summary>
      <div className="engine-selectors"><SearchField label={ally.name+'模拟音擎'} restrict
        value={!t.engineOverride ? 'follow' : t.engineOverride.name ? engineKey(t.engineOverride) : 'off'}
        options={[{value:'follow',label:'跟随实装音擎'},{value:'off',label:'模拟卸下音擎'},...choices]}
        onChange={v=>{
          const w=choices.find(o=>o.value===v)?.engine
          update({...t,triggerEngine:false,engineConditions:{},engineOverride:v==='follow' ? undefined : w ? {name:w.name,level:w.level || 0,rank:w.rank || 1} : {name:''}})
        }} />
        {!!engine.name && <Field title="音擎阶段"><Select aria-label={ally.name+'音擎阶段'} value={engine.rank || 1}
          items={[1,2,3,4,5].map(n=>[n,n+' 阶'])} onChange={e=>update({...t,engineOverride:{name:engine.name,level:engine.level || 0,rank:Number(e.target.value)}})} /></Field>}
      </div>
    </details>
    {engineRule?.trigger && (!engine.specialty || engine.specialty===ally.specialty) && <label className="check">
      <input type="checkbox" checked={!!t.triggerEngine} onChange={e=>update({...t,triggerEngine:e.target.checked})} />
      {engineRule.trigger} · {formatBonuses(engineRule.triggeredBuff)}
    </label>}
    <div className="support-subhead"><b>驱动盘</b><small>{member ? Object.entries(member.sets).map(([name,n])=>name+' ×'+n).join(' · ') || '六槽为空' : ''}</small></div>
    {member?.effectiveHits && <EffectiveAffixes plan={member.effectivePlan} hits={member.effectiveHits} />}
    <div className="support-slots">{slots.map(n=>{
      const d=discAt(n)
      return <button type="button" key={n} aria-label={'调整'+ally.name+' '+n+' 号位'} aria-pressed={slot===n} onClick={()=>selectSlot(slot===n ? 0 : n)}>
        <small>{n} 号位</small><Artwork src={d?.icon} alt="" fallback={<span className="mini-sleeve">{d ? '◉' : '—'}</span>} />
        <b>{d?.set || '空槽'}</b>
      </button>
    })}</div>
    {slot>0 && <div className="slot-swap"><SearchField label={ally.name+' '+slot+' 号位换盘'} restrict
      value={swap ? (swap.id || 'off') : 'follow'} onChange={setDisc}
      options={[{value:'follow',label:'跟随实装'+(worn(slot) ? ' · '+worn(slot).set : ' · 空槽')},{value:'off',label:'模拟卸下驱动盘'},
        ...ws.discs.filter(eligible).map(d=>({value:d.id,label:d.set+' · Lv.'+d.level+' · '+statText(d.main,ws.stats),
          alias:(d.owner || '空闲')+' · '+statText(d.sub,ws.stats,substatOrder(d,ws.stats).keys)+' · '+d.id.slice(0,8)}))]} />
      {selected && <div className="support-disc-stats"><DiscAttributes disc={selected} stats={ws.stats} plan={ally.effectivePlan} /></div>}
    </div>}
    {t.set && !t.followEquippedSet && !overrides.length && <div className="pinned-set"><span>方案指定四件套 · {t.set}</span><button className="quiet" onClick={()=>update({...t,set:''})}>改为跟随实装</button></div>}
    {[...(member?.engineConditions || []).map(rule=>[rule,'engineConditions']), ...(member?.setTriggerRules || []).map(rule=>[rule,'setTriggers'])].map(([rule,group]) => {
      const scale = !rule.discrete && rule.max === 1 ? 100 : 1
      const quantity = scale === 100 ? '受益覆盖率（%）' : rule.discrete ? '已触发层数' : '有效平均层数'
      const source = rule.source === 'preset' ? '队友预设' : triggerSources[rule.source] || rule.source
      const name = rule.name.replace('/', ' · ')
      if (rule.source === 'ineligible') return <small key={rule.name}>{name} · {rule.reason}</small>
      return <Field key={rule.name} title={name+' · '+quantity}>
        <input type="number" step={rule.discrete ? 1 : 'any'} min="0" max={rule.max*scale} aria-label={ally.name+rule.name+'触发值'}
          placeholder={rule.source === 'unknown' ? '待估算' : String(Number((rule.value*scale).toFixed(3)))}
          value={t[group]?.[rule.name] == null ? '' : Number((t[group][rule.name]*scale).toFixed(3))}
          onChange={e => {
            const next={...t[group]}
            if (e.target.value === '') delete next[rule.name]
            else if (e.target.validity.valid) next[rule.name]=Number(e.target.value)/scale
            else return
            update({...t,[group]:next})
          }} />
        <small>{rule.label}</small>
        <small>{source}{rule.reason && ' · '+rule.reason}</small>
        {ws.setTriggers?.[rule.name]?.wearerCritThreshold > 0 && <label>佩戴者战斗暴击率（%）
          <input type="number" min="0" max="200" step="any" value={t.wearerCritRate == null ? '' : Number((100*t.wearerCritRate).toFixed(3))}
            placeholder={member.setWearerCrit == null ? '待确认' : String(Number((100*member.setWearerCrit).toFixed(3)))}
            onChange={e=>{if(e.target.validity.valid) update({...t,wearerCritRate:e.target.value === '' ? undefined : Number(e.target.value)/100})}} />
        </label>}
      </Field>
    })}
    <div className="support-effects" aria-live="polite" aria-busy={!!preview?.pending}><b>提供给主角的加成</b>
      {member && !preview?.pending ? <>
        <SupportPanelInputs member={member} />
        {member.effects?.map((v,i)=><div key={i}><strong>{v.name}</strong><span>{formatBonuses(v.buff)}</span><small>{v.condition}</small></div>)}
        {!member.effects?.length && <small>当前配置没有已计入的队伍加成。</small>}
        {member.warnings?.map(w=><small className="record-warning" key={w}>{w}</small>)}
      </> : <small>{preview?.error ? '请调整上方装备。' : '正在计算加成…'}</small>}
    </div>
    {(member?.panelInputs?.length>0 || t.outGameBuff) && <details className="gear-edit"><summary>模拟队友局外补充{t.outGameBuff && ' · '+formatBonuses(t.outGameBuff)}</summary>
      <div className="bonus-inputs">{[...new Set([...(member?.panelInputs || []).map(p=>p.stat),...Object.keys(t.outGameBuff || {})])].map(stat=>
        <BonusField key={stat} stat={stat} value={t.outGameBuff?.[stat]} scope={ally.name+'局外'} onChange={(key,raw)=>{
          const next={...t.outGameBuff}
          if (raw==='' || !Number(raw)) delete next[key]
          else next[key]=Number(raw)/(flat.has(key)?1:100)
          update({...t,outGameBuff:Object.keys(next).length ? next : undefined})
        }} />)}</div>
    </details>}
  </div>
}

export function TeamConfig({ ws,agent,team,setTeam,include,preview,stun,rank,weights }) {
  const update=(i,v)=>setTeam(prev=>Array.from({length:2},(_,n)=>n===i ? v : prev[n] || {name:'',mode:'imported'}))
  const names = team.map(t => t.name).filter(Boolean)
  return <Panel collapsible defaultOpen title="队友与练度" side={<small>{names.length > 0 && names.join('、') + ' · '}{names.length} / 2</small>}>
    {names.length > 0 && weights?.sequence && weights.reference &&
      <details className="gear-edit team-rotation">
        <summary>{agent} · 影画 {rank}　{weights.teammates?.length ? '配队手法' : '参考手法'}　{weights.reference}　<small>{stun ? '敌人失衡' : '敌人未失衡'}</small></summary>
        <ol>{weights.sequence.steps.map((step,i)=><li key={i}>
          {step.technique}{step.count>1 && ' ×'+step.count}
          {Object.entries(weights.windowSteps || {}).map(([key, levels])=>levels[i]>0 &&
            <small key={key}>{key}{levels[i]>1 && ' ×'+levels[i]}</small>)}
        </li>)}</ol>
        <p className="hint">{weights.reason}</p>
      </details>}
    <div className="team-lineup">{[0,1].map(i=>{
      const t=team[i] || {name:'',mode:'imported'}
      const ally=ws.agents.find(a=>a.name===t.name)
      return <div key={i} className="team-slot">
        <div className="support-select">
          {ally && <Artwork src={ally.portrait} alt="" />}
          <AgentPicker optional label={'队友 '+(i+1)} value={t.name} agents={ws.agents.filter(a=>a.name!==agent && a.name!==team[1-i]?.name)}
            onChange={name=>{if(name!==t.name) update(i,{name,mode:'imported'})}} />
        </div>
        {ally && <article className="support-member" key={ally.name} aria-label={ally.name+'的模拟装备'}>
          <h3>{shortName(ally)} <small>{t.rankOverride != null ? '模拟影画 '+t.rankOverride+'（战绩 '+ally.rank+'）' : '影画 '+(t.mode ? ally.rank : t.rank ?? 0)}</small></h3>
          <Teammate {...{t,ally,ws,preview,include,team}} member={preview?.members?.find(m=>m.name===t.name)} update={v=>update(i,v)} />
        </article>}
      </div>
    })}</div>
    {preview?.error && <p role="alert" className="record-warning">{preview.error} <button type="button" className="link" onClick={preview.retry}>重试队友预览</button></p>}
    {preview?.effects?.filter(e=>!preview.members.some(m=>m.effects?.some(v=>v.name===e.name && v.condition===e.condition))).map(e=>
      <div className="party-resonance" key={e.name}><b>{e.name}</b> {formatBonuses(e.buff)} <small>{e.condition}</small></div>)}
  </Panel>
}
