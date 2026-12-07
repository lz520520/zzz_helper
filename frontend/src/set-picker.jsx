import React, { useState } from 'react'

export function setChoices(input, role) {
  return [...new Set([...(input[role+'Sets'] || []), input[role]].map((v) => v?.trim()).filter(Boolean))]
}

export function SetFilterSummary({ four, two, keepSets, worn }) {
  return <span className="disc-summary-sets">
    {(!keepSets || four.length > 0 || two.length > 0) && [['四件套', four], ['两件套', two]].map(([label, names]) => (
      <span key={label}><b>{label}{names.length === 1 ? '固定' : names.length ? '候选' : '未指定'}</b>{names.length > 0 && ' ' + names.join('、')}</span>
    ))}
    {keepSets && <span><b>保持当前件数</b> {worn || '未装备'}</span>}
  </span>
}

export function SetPicker({ label, choices, selected, onChange }) {
  const [query, setQuery] = useState('')
  const matches = [...new Set([...choices, ...selected])].filter((name) => name.includes(query.trim()))
  return <details className="set-picker">
    <summary><strong>{label}</strong><span>{selected.length ? selected.join('、') : '不限套装'}</span></summary>
    <div className="set-picker-body">
      <input type="search" aria-label={'搜索'+label} value={query} placeholder="输入套装名称" onChange={(e) => setQuery(e.target.value)} />
      <div className="set-picker-list" role="group" aria-label={label}>
        {matches.map((name) => <label className="check" key={name}><input type="checkbox" checked={selected.includes(name)}
          onChange={(e) => onChange(e.target.checked ? [...selected, name] : selected.filter((s) => s !== name))} />{name}</label>)}
        {!matches.length && <p className="hint">没有匹配的套装</p>}
      </div>
      {!!selected.length && <button type="button" onClick={() => onChange([])}>清空{label}</button>}
    </div>
  </details>
}
