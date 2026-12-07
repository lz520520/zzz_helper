import React, { useState, useEffect } from 'react'
import { SearchField } from './search-field'
import {
  api,
  Field,
  Panel,
  Select,
  JsonEditor,
  readObject,
  moves,
  sources,
} from './shared'

export function RuleEditor({ ws, act, busy, notify }) {
  const [set, setSet] = useState(''),
    [effects, setEffects] = useState([]),
    [base, setBase] = useState(''),
    [reason, setReason] = useState('')
  const [catalog, setCatalog] = useState([])
  useEffect(() => {
    api('catalog')
      .then(setCatalog)
      .catch((e) => notify(e.message))
  }, [ws.rules.map((r) => r.updated).join(',')])
  function select(name) {
    setSet(name)
    const options = ws.rules.filter((r) => r.set === name),
      r = options.find((x) => x.source === 'user') || options[0],
      builtin = catalog.find((s) => s.name === name)
    setEffects(
      (r?.scoped || builtin?.scoped || []).map((e) => ({
        ...e,
        bonus: e.bonus * 100,
      })),
    )
    setBase(r?.twoPiece ? JSON.stringify(r.twoPiece) : '')
    setReason(r?.reason || '')
  }
  const change = (i, props) =>
    setEffects(effects.map((e, j) => (i === j ? { ...e, ...props } : e)))
  return (
    <Panel collapsible className="rule-editor" title="驱动盘套装规则" side={set && <small>{set}</small>}>
      <p className="hint">
        填写按招式生效的常驻增伤。四件套触发覆盖率和层数可在「单盘替换与战斗条件」调整。
      </p>
      <SearchField label="套装名" options={ws.sets} value={set} onChange={select} />
      {effects.map((e, i) => (
        <div className="rule" key={i}>
          <div className="form-grid">
            <Field title="所需件数">
              <Select
                items={[2, 4]}
                value={e.pieces}
                onChange={(v) => change(i, { pieces: Number(v.target.value) })}
              />
            </Field>
            <Field title="增伤（%）">
              <input
                type="number"
                step="any"
                value={e.bonus}
                onChange={(v) => change(i, { bonus: v.target.value })}
              />
            </Field>
            <button
              type="button"
              onClick={() => setEffects(effects.filter((_, j) => j !== i))}
            >
              移除效果
            </button>
          </div>
          <div className="actions">
            {ws.moves.map((m) => (
              <label className="check" key={m}>
                <input
                  type="checkbox"
                  checked={e.moves.includes(m)}
                  onChange={(v) =>
                    change(i, {
                      moves: v.target.checked
                        ? [...e.moves, m]
                        : e.moves.filter((x) => x !== m),
                    })
                  }
                />
                {moves[m]}
              </label>
            ))}
          </div>
        </div>
      ))}
      <button
        onClick={() =>
          setEffects([...effects, { pieces: 4, moves: ['basic'], bonus: 20 }])
        }
      >
        ＋ 添加限定效果
      </button>
      <Field title="二件套局外属性（选填，百分比用小数）">
        <JsonEditor rows={2} value={base} onChange={setBase} />
      </Field>
      <Field title="效果依据">
        <input
          value={reason}
          onChange={(e) => setReason(e.target.value)}
          placeholder="填写游戏内套装说明或测试依据"
        />
      </Field>
      <button
        disabled={busy || !set.trim() || !reason.trim()}
        onClick={() =>
          act('保存套装效果', async () => {
            await api('set_rule_save', {
              set,
              scoped: effects.map((e) => ({
                ...e,
                bonus: Number(e.bonus) / 100,
              })),
              twoPiece: base.trim() ? readObject(base) : null,
              reason,
            })
            notify('套装效果已保存')
          })
        }
      >
        保存套装效果
      </button>
      {ws.rules.length > 0 && (
        <div className="meta-line">
          {ws.rules.map((r) => (
            <span key={r.set + r.source}>
              {r.set} · {sources[r.source]}
            </span>
          ))}
        </div>
      )}
    </Panel>
  )
}
