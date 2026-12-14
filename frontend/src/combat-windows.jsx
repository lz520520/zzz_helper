import React from 'react'

export function CombatWindows({rules, config, change, windowSteps}) {
  if (!rules?.length) return null
  function set(group, name, value) {
    const next={...config[group]}
    if (value===undefined) delete next[name]
    else next[name]=value
    change({...config,[group]:next})
  }
  function reset(name) {
    const combatWindows={...config.combatWindows}, combatStacks={...config.combatStacks}
    delete combatWindows[name]
    delete combatStacks[name]
    change({...config,combatWindows,combatStacks})
  }
  return <details className="gear-edit"><summary>角色战斗条件</summary>
    {rules.map(rule=>{
      const manual = config.combatWindows?.[rule.name] != null || config.combatStacks?.[rule.name] != null
      const steps = !manual && windowSteps?.[rule.name]
      if (steps) return <div key={rule.name}>
        <div className="actions"><b>{rule.name} · 按手法逐招计算</b>
          <button type="button" className="link" onClick={()=>set('combatWindows',rule.name,true)}>改为手动</button></div>
        <small>{steps.map(n=>rule.maxStacks ? n+' 层' : n ? '生效' : '未生效').join(' → ')}</small>
      </div>
      return <div key={rule.name}>
      <label className="check"><input type="checkbox" checked={config.combatWindows?.[rule.name] ??
        (config.combatStacks?.[rule.name] != null ? config.combatStacks[rule.name] > 0 : rule.active)}
        onChange={e=>set('combatWindows',rule.name,e.target.checked)} />{rule.name}</label>
      {rule.maxStacks>0 && <label>层数 <input type="number" min="0" max={rule.maxStacks} step="1" aria-label={rule.name+'层数'}
        value={config.combatStacks?.[rule.name] ?? ''} placeholder={String(rule.stacks || 0)}
        onChange={e=>{if(e.target.value==='') set('combatStacks',rule.name,undefined)
          else if(e.target.validity.valid) set('combatStacks',rule.name,Number(e.target.value))}} /></label>}
      <small>{rule.reason}</small>
      {manual && <button type="button" className="link" onClick={()=>reset(rule.name)}>恢复自动</button>}
    </div>})}
  </details>
}
