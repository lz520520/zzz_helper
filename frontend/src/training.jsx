import React, { useEffect, useState } from 'react'
import { api, Field, Select, num } from './shared'
import { SearchField } from './search-field'
import { elements } from './records'
import { CombatWindows } from './combat-windows'

const skills = {basic_attack:'普通攻击', dodge:'闪避', assist:'支援技', special_attack:'特殊技', chain_attack:'连携与终结'}
function updated(object, key, value) {
  const next = {...object}
  if (value === undefined || value === '') delete next[key]
  else next[key] = value
  return next
}
function LevelField({title, value, inherited, max, min=0, change}) {
  return <Field title={title}><input aria-label={title} type="number" min={min} max={max} step="1" value={value ?? ''}
    placeholder={inherited == null ? '未记录' : String(inherited)}
    onChange={e => {if (e.target.value === '') change(undefined); else if (e.target.validity.valid) change(Number(e.target.value))}} /></Field>
}
function ActionSequence({techniques, sequence, change, loading}) {
  const [name,setName]=useState(''), [stage,setStage]=useState(''), [element,setElement]=useState('')
  const [count,setCount]=useState('1')
  const action=techniques.find(t=>t.name===name)
  const row=action?.rows.find(r=>r.name===stage) || action?.rows[0]
  const hitElement=action?.element || element
  const canAdd=!loading && row?.damage>0 && hitElement && Number.isSafeInteger(Number(count)) && Number(count)>0
  return <fieldset className="scope-slots" aria-busy={loading}>
    <legend>招式倍率与本次手法</legend>
    <div className="form-grid">
      <SearchField label="选择招式" restrict value={name} options={techniques.map(t=>({value:t.name,label:t.name}))}
        onChange={v=>{setName(v);setStage('');setElement('')}}/>
      {action && <>
        <Field title="分段"><Select value={row?.name || ''} items={action.rows.map(r=>[r.name,r.name])} onChange={e=>setStage(e.target.value)} /></Field>
        {action.element ? <Field title="伤害属性"><span>{elements[action.element]}</span></Field> :
          <Field title="该段伤害属性"><Select value={element} blank="按实际命中选择" items={Object.entries(elements)} onChange={e=>setElement(e.target.value)} /></Field>}
        <Field title="次数"><input type="number" min="1" step="1" value={count} onChange={e=>setCount(e.target.value)} /></Field>
      </>}
    </div>
    {row && <div className="actions"><span className="muted">{action.level ? 'Lv.'+action.level : '技能等级未记录'}　
      {Object.entries({damage:'伤害',daze:'失衡',abloom:'异放',flare:'耀变',polarity:'极性紊乱附伤',summon:'召唤物伤害'}).filter(([key])=>row[key]!=null).map(([key,label])=>label+' '+num(row[key])+'%').join(' · ') || '当前等级缺少倍率'}
      {row.scaleStat==='hp' && ' × 最大生命值'}
      {(row.scaleStat==='anomaly_proficiency' || row.polarity!=null) && ' × 异常精通'}
    </span><button type="button" disabled={!canAdd} onClick={()=>change([...sequence,{technique:name,stage:row.name,count:Number(count),element:hitElement}])}>加入手法</button></div>}
    {action?.additionalSource && <small><a href={action.additionalSource} target="_blank" rel="noreferrer">补录倍率来源</a></small>}
    {action?.condition && <p className="hint">{action.condition}</p>}
    {sequence.length>0 && <>
      <ol className="action-sequence">{sequence.map((s,i)=><li key={i}><span>{s.technique} · {s.stage}　{elements[s.element]} ×{s.count}</span>
        <button type="button" className="link" aria-label={'移除第'+(i+1)+'步'} onClick={()=>change(sequence.filter((_,j)=>j!==i))}>移除</button></li>)}</ol>
      <button type="button" className="link" onClick={()=>change([])}>清空本次手法</button>
    </>}
  </fieldset>
}
export function Training({agent, rules, training, change, coreActive, setCoreActive, role, setRole, windowSteps, sequence, changeSequence}) {
  const [open,setOpen]=useState(false)
  const [data,setData]=useState(null)
  const key=JSON.stringify({agent:agent.name,training})
  useEffect(()=>{
    if (!open) return
    const ctl=new AbortController()
    api('training_preview',JSON.parse(key),ctl.signal)
      .then(value=>{if(!ctl.signal.aborted)setData({key,value})})
      .catch(error=>{if(!ctl.signal.aborted)setData({key,error:error.message})})
    return ()=>ctl.abort()
  },[open,key,agent.updated])
  const set=(k,v)=>change(updated(training,k,v))
  const gear=training.engine || {}
  const setGear=(k,v)=>{
    const next=updated(gear,k,v)
    set('engine',Object.keys(next).length ? next : undefined)
  }
  const name=gear.name ?? agent.engine
  const selected=data?.key===key ? data : null
  const resolved=selected?.value || (!selected && data?.value)
  const touched=Object.keys(training).length>0 || coreActive!=null || Object.keys(role.combatWindows || {}).length>0 || Object.keys(role.combatStacks || {}).length>0
  return <details className="panel" open={open} onToggle={e=>setOpen(e.currentTarget.open)}>
    <summary>模拟练度 <small>{training.rank != null
      ? '战绩 ' + agent.rank + ' 影 → 模拟 ' + training.rank + ' 影'
      : touched ? '已调整' : '跟随当前战绩'}</small></summary>
    {open && <>
      <div className="form-grid">
        <LevelField title="代理人等级" min={1} max={60} value={training.level} inherited={agent.level} change={v=>change(updated(updated(training,'promotion',undefined),'level',v))} />
        <LevelField title="影画" max={6} value={training.rank} inherited={agent.rank} change={v=>set('rank',v)} />
        {resolved?.maxPotential>0 && <LevelField title="潜能影像" max={resolved.maxPotential} value={training.potential} inherited={agent.potential} change={v=>set('potential',v)}/>}
        <Field title="核心技"><Select value={training.core ?? ''} blank="跟随当前练度" items={['初始','A','B','C','D','E','F'].map((v,i)=>[i,v])} onChange={e=>set('core',e.target.value==='' ? undefined : Number(e.target.value))} /></Field>
        {[10,20,30,40,50].includes(training.level ?? agent.level) && <Field title="代理人突破"><Select value={training.promotion ?? ''} blank="跟随已知阶段" items={[-1,0].map((v,i)=>[(training.level ?? agent.level)/10+v,i ? '突破后' : '突破前'])} onChange={e=>set('promotion',e.target.value===''?undefined:Number(e.target.value))}/></Field>}
        {Object.entries(skills).map(([k,label])=><LevelField key={k} title={label+'等级'} min={1} max={16} value={training.skills?.[k]}
          inherited={resolved?.skills?.[k] ?? agent.skills?.find(s=>s.kind===k)?.level} change={v=>{
            const next=updated(training.skills,k,v);set('skills',Object.keys(next).length ? next : undefined)
          }} />)}
      </div>
      <div className="form-grid">
        <SearchField label="模拟音擎" restrict value={gear.name===undefined?'follow':gear.name || 'off'}
          options={[{value:'follow',label:'跟随实装'+(agent.engine?' · '+agent.engine:'')},{value:'off',label:'卸下音擎'},...rules.map(w=>({value:w.name,label:w.name}))]}
          onChange={v=>set('engine',v==='follow'?undefined:v==='off'?{name:''}:v===agent.engine?{name:v}:{name:v,rank:1,level:60})}/>
        {name && <>
          <LevelField title="音擎等级" max={60} value={gear.level} inherited={name===agent.engine ? agent.engineLevel : undefined}
            change={v=>set('engine',updated(updated(gear,'promotion',undefined),'level',v))}/>
          <LevelField title="音擎精炼" min={1} max={5} value={gear.rank} inherited={name===agent.engine?agent.engineRank:1} change={v=>setGear('rank',v)} />
          {[10,20,30,40,50].includes(gear.level ?? agent.engineLevel) && <Field title="音擎突破"><Select value={gear.promotion ?? ''} blank="跟随已知阶段" items={[-1,0].map((v,i)=>[(gear.level ?? agent.engineLevel)/10+v,i?'突破后':'突破前'])} onChange={e=>setGear('promotion',e.target.value===''?undefined:Number(e.target.value))}/></Field>}
        </>}
      </div>
      {resolved?.coreWindow && <Field title={resolved.coreWindow.condition}><Select value={coreActive==null?'':String(coreActive)}
        blank={'参考状态 · '+(resolved.coreWindow.defaultActive?'生效':'未触发')} items={[['true','生效'],['false','未触发']]} onChange={e=>setCoreActive(e.target.value===''?null:e.target.value==='true')}/></Field>}
      <CombatWindows rules={resolved?.combatWindows} config={role} change={setRole} windowSteps={windowSteps}/>
      {resolved?.rankNotes && <details><summary>影画与手法条件</summary>{Object.entries(resolved.rankNotes).map(([rank,note])=>
        <p key={rank}><b>影画 {rank} · {resolved.rank>=Number(rank)?'已解锁':'未解锁'}</b>　{note}</p>)}</details>}
      {resolved && <p className="hint">角色本体　生命 {num(resolved.character.hp)}　攻击 {num(resolved.character.attack)}　防御 {num(resolved.character.defense)}{resolved.engine.name && '　·　音擎'+(resolved.engineEligible?'特性匹配':'仅基础与进阶属性生效')}</p>}
      {(resolved?.techniques?.length>0 || sequence.length>0) && <ActionSequence techniques={resolved?.techniques || []} sequence={sequence} change={changeSequence} loading={!selected || !!selected.error}/>}
      {selected?.error && <p role="alert">{selected.error}</p>}
      {touched && <button type="button" onClick={()=>{change({});setCoreActive(null);setRole({})}}>恢复实装练度</button>}
    </>}
  </details>
}
