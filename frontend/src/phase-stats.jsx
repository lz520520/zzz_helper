import React, { useState } from 'react'
import { elements, panelFields } from './records'
import { Field, Panel, Select, num } from './shared'

export const fields = {
  ...panelFields, fire_sharp_bonus: '火属性锐化增伤', fire_sharp_ignore: '火属性锐化无视防御',
  common_damage_bonus: '通用伤害加成', common_sheer_damage_bonus: '通用贯穿增伤',
  hp_bonus: '生命值加成', attack_bonus: '攻击力加成', defense_bonus: '防御力加成', impact_bonus: '冲击力加成',
  energy_regen_bonus: '能量回复加成', anomaly_mastery_bonus: '异常掌控加成',
  shield_bonus: '施加护盾量', daze_bonus: '攻击造成的失衡值', anomaly_damage_bonus: '异常与紊乱伤害', unstunned_stun_bonus:'未失衡时的失衡易伤',
  buildup_resistance_reduction: '对应属性异常积蓄抗性降低', anomaly_crit_rate:'异常暴击率', anomaly_crit_damage:'异常暴击伤害', energy_gain_bonus:'能量获得效率',
  damage_taken_bonus: '目标易伤', final_damage_bonus: '最终伤害加成', buildup_bonus: '属性异常积蓄效率', disorder_damage_bonus: '紊乱伤害加成',
  abloom_damage_bonus: '异放伤害加成', wind_reaction_bonus: '乱流与风化伤害加成', electric_sharp_bonus: '电属性锐化增伤',
  energy_per_trigger: '单次回复能量',
  veil_vulnerability_cap: '帷幕易伤上限', reaction_coefficient_add: '追加反应倍率',
  defense_reduction: '减防', damage_resistance: '伤害抗性', stun_damage_multiplier: '失衡易伤',
  ...Object.fromEntries(Object.entries(elements).map(([key, label]) => [key+'_sheer_damage_bonus',label+'属性贯穿增伤'])),
}
export const flat = new Set(['hp','attack','defense','impact','energy_regen','energy_per_trigger','anomaly_mastery','anomaly_proficiency','penetration','sheer_force'])
export function statValue(key, value) {
  if (key === 'energy_regen') return value.toFixed(2)
  return flat.has(key) ? num(value) : num(value*100)+'%'
}

export function statDelta(key, value) {
  const n = Number((value * (flat.has(key) ? 1 : 100)).toFixed(2))
  return n ? (n > 0 ? '+' : '−') + num(Math.abs(n)) + (flat.has(key) ? '' : ' 个百分点') : ''
}

export function formatBonuses(stats) {
  return Object.entries(stats || {}).filter(([,v]) => v !== 0).map(([key,v]) =>
    (fields[key] || key)+' '+(v>0 ? '+' : '')+statValue(key,v)).join(' · ')
}

const common = ['attack','attack_bonus','critical_rate','critical_damage']
export function BonusField({ stat, value, scope, onChange }) {
  const [draft,setDraft]=useState(null)
  const amount=value==null ? '' : Number((value*(flat.has(stat)?1:100)).toFixed(6))
  return <Field title={fields[stat] || stat}><div className="unit">
    <input type="number" step="any" aria-label={scope+'额外'+(fields[stat] || stat)} placeholder="0"
      value={draft ?? amount} onBlur={()=>setDraft(null)} onChange={e=>{
        setDraft(e.target.value)
        if (!e.target.validity.badInput) onChange(stat,e.target.value)
      }} /><span>{flat.has(stat) ? '点' : '%'}</span>
  </div></Field>
}
export function ExtraStats({ actor, outside, combat, setOutside, setCombat }) {
  const [phase,setPhase]=useState('combat')
  const [extra,setExtra]=useState({panel:[],combat:[]})
  const values=phase==='combat' ? combat : outside
  const update=phase==='combat' ? setCombat : setOutside
  const keys=[...new Set([...common,...(actor?.specialty==='armorer' ? ['defense','sharp_crit_damage'] : []),...Object.keys(values),...extra[phase]])]
  const setValue=(key,raw) => {
    const next={...values}
    if (raw==='' || !Number.isFinite(Number(raw)) || Number(raw)===0) delete next[key]
    else next[key]=Number(raw)/(flat.has(key) ? 1 : 100)
    update(next)
  }
  const scope=phase==='combat' ? '局内' : '局外'
  const outsideCount = Object.values(outside).filter(v => v !== 0).length
  const combatCount = Object.values(combat).filter(v => v !== 0).length
  return <Panel collapsible className="extra-stats" title="额外属性"
    side={<small>{outsideCount || combatCount ? `局外 ${outsideCount} 项 · 局内 ${combatCount} 项` : '未添加'}</small>}>
    <div className="segmented" role="group" aria-label="额外属性生效阶段">
      {[['panel','局外'],['combat','局内']].map(([id,label])=><button key={id} aria-pressed={phase===id} onClick={()=>setPhase(id)}>{label}补充</button>)}
    </div>
    <p className="hint">{scope==='局外' ? '局外补充先计入面板，再结算属性转换与战斗加成。' : '局内补充在进战后生效。'}数值只加给{actor?.shortName || actor?.name || '当前代理人'}，两套配装共用。</p>
    <div className="bonus-inputs">{keys.map(key=><BonusField key={phase+key} stat={key} value={values[key]} scope={scope} onChange={setValue} />)}</div>
    <div className="bonus-tools"><Select aria-label={'添加'+scope+'补充属性'} value="" blank="添加其他属性"
      items={Object.entries(fields).filter(([key])=>!keys.includes(key) && key!=='sheer_force')}
      onChange={e=>setExtra({...extra,[phase]:[...extra[phase],e.target.value]})} />
      {!!Object.keys(values).length && <button className="quiet" onClick={()=>update({})}>清空{scope}补充</button>}</div>
  </Panel>
}
