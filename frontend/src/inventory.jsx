import React, { useState } from 'react'
import { SearchField } from './search-field'
import { DiscCard } from './records'
import { DiscLibrary } from './disc-library'
import {
  api,
  Field,
  Select,
  Panel,
  JsonEditor,
  readObject,
  Original,
  substatOrder,
} from './shared'

export function DiscForm({ ws, initial = {}, reviewImage, act, busy, onDone, notify }) {
  const [name, setName] = useState(initial.set || ''),
    [slot, setSlot] = useState(initial.slot || 1),
    [level, setLevel] = useState(initial.level ?? 15),
    [owner, setOwner] = useState(
      initial.owner ||
        (initial.unverified || (initial.image && !initial.id)
          ? '@unknown'
          : ''),
    ),
    [distinct, setDistinct] = useState(false)
  const fields = Object.fromEntries(ws.stats.map((s) => [s.key, s]))
  const initialOrder = substatOrder(initial, ws.stats)
  const [gameOrder, setGameOrder] = useState(initialOrder.source === 'game' || (!initial.id && !initial.image))
  const rows = (entries) =>
    entries.map(([k, v]) => ({
      key: k,
      value: Number((v * (fields[k]?.percent ? 100 : 1)).toFixed(4)),
    }))
  const [main, setMain] = useState(
      rows(Object.entries(initial.main || {}))[0] || { key: 'hp', value: '' },
    ),
    [sub, setSub] = useState(() => rows(initialOrder.keys.map(k => [k, initial.sub[k]])))
  function moveUp(i) {
    const next = [...sub]
    next[i - 1] = sub[i]
    next[i] = sub[i - 1]
    setSub(next)
    setGameOrder(true)
  }
  function row(it, change, del, allowed, index) {
    return (
      <div className="stat-row">
        <Select
          aria-label="词条属性"
          value={it.key}
          items={allowed.map((s) => [
            s.key,
            s.label + (s.percent ? ' (%)' : ''),
          ])}
          onChange={(e) => change({ ...it, key: e.target.value })}
        />
        <input
          aria-label="词条数值"
          type="number"
          min="0"
          step="any"
          placeholder="数值"
          value={it.value}
          onChange={(e) => change({ ...it, value: e.target.value })}
        />
        {del && <button type="button" aria-label={'上移第 ' + (index + 1) + ' 条副词条'}
          title="按游戏内顺序上移" disabled={index === 0} onClick={() => moveUp(index)}>↑</button>}
        {del && (
          <button type="button" aria-label="移除词条" onClick={del}>
            ×
          </button>
        )}
      </div>
    )
  }
  function serialize(items) {
    const out = {}
    for (const it of items) {
      if (!fields[it.key] || !(Number(it.value) > 0))
        throw Error('请填写有效的词条数值')
      if (it.key in out) throw Error('同类词条重复')
      out[it.key] = Number(
        (Number(it.value) / (fields[it.key].percent ? 100 : 1)).toFixed(8),
      )
    }
    return out
  }
  return (
    <form
      className="disc-form"
      onSubmit={(e) => {
        e.preventDefault()
        act('保存驱动盘', async () => {
          await api('disc_save', {
            disc: {
              id: initial.id || '',
              image: reviewImage,
              set: name.trim(),
              slot: Number(slot),
              level: Number(level),
              main: serialize([main]),
              sub: serialize(sub),
              subOrder: gameOrder && sub.length ? { game: sub.map(item => item.key) } : undefined,
              owner: owner === '@unknown' ? '' : owner,
              unverified: owner === '@unknown',
            },
            distinct,
          })
          notify('驱动盘已入库')
          onDone?.()
        })
      }}
    >
      <div className="form-grid">
        <SearchField label="套装名称" required options={ws.sets} value={name} onChange={setName} />
        <Field title="槽位">
          <Select
            items={[1, 2, 3, 4, 5, 6]}
            value={slot}
            onChange={(e) => {
              const n = Number(e.target.value)
              setSlot(n)
              if (n <= 3)
                setMain({ key: ['hp', 'attack', 'defense'][n - 1], value: '' })
            }}
          />
        </Field>
        <Field title="等级">
          <input
            type="number"
            min="0"
            max="15"
            value={level}
            onChange={(e) => setLevel(e.target.value)}
          />
        </Field>
      </div>
      <div className="columns">
        <div>
          <h3>主词条</h3>
          {row(main, setMain, null, ws.stats)}
          {!initial.id && (
            <Field title="当前佩戴者">
              <Select
                items={[
                  ['@unknown', '佩戴者待确认'],
                  ...ws.agents.map((a) => [a.name, a.name]),
                ]}
                blank="确认未装备"
                value={owner}
                onChange={(e) => setOwner(e.target.value)}
              />
            </Field>
          )}
        </div>
        <div>
          <h3>副词条</h3>
          {initialOrder.source === 'game'
            ? <small>按游戏内从上到下排列</small>
            : <label className="check"><input type="checkbox" checked={gameOrder}
                onChange={e => setGameOrder(e.target.checked)} />按游戏内从上到下的顺序保存</label>}
          {sub.map((it, i) => (
            <React.Fragment key={i}>
              {row(
                it,
                (n) => setSub(sub.map((v, j) => (j === i ? n : v))),
                () => setSub(sub.filter((_, j) => j !== i)),
                ws.stats.filter((s) => s.roll),
                i,
              )}
            </React.Fragment>
          ))}
          {sub.length < 4 && (
            <button
              type="button"
              onClick={() =>
                setSub([
                  ...sub,
                  {
                    key:
                      ws.stats.find(
                        (s) =>
                          s.roll &&
                          s.key !== main.key &&
                          !sub.some((v) => v.key === s.key),
                      )?.key || 'attack',
                    value: '',
                  },
                ])
              }
            >
              ＋ 添加词条
            </button>
          )}
        </div>
      </div>
      {!initial.id && (
        <label className="check">
          <input
            type="checkbox"
            checked={distinct}
            onChange={(e) => setDistinct(e.target.checked)}
          />
          另有一张实物盘，保留同属性副本
        </label>
      )}
      <button className="primary" disabled={busy}>
        保存驱动盘
      </button>
    </form>
  )
}

export function Inventory(props) {
  const { ws, act, busy, notify } = props
  const [edit, setEdit] = useState(null)
  function show(d) {
    setEdit(d)
    window.scrollTo(0, 0)
  }
  return (
    <>
      <div className="page-title">
        <h1>驱动盘库</h1>
        <button className="primary" onClick={() => setEdit({})}>
          ＋ 录入驱动盘
        </button>
      </div>
      {edit && (
        <Panel
          title={edit.id ? '编辑驱动盘' : '录入驱动盘'}
          side={<button onClick={() => setEdit(null)}>关闭</button>}
        >
          {edit.image && <Original id={edit.image} />}{' '}
          {edit.unknown?.length > 0 && (
            <p className="hint">
              战绩中未收录的属性 · {edit.unknown.join(' / ')}
            </p>
          )}
          {edit.id && (
            <div className="inventory-edit-head">
              <DiscCard disc={edit} stats={ws.stats} />
              <div>
                <small>实例 {edit.id}</small>
                <Field title="当前佩戴者">
                  <Select
                    disabled={!!busy}
                    items={ws.agents.map((a) => a.name)}
                    blank={edit.unverified ? '待确认' : '未装备'}
                    value={edit.owner || ''}
                    onChange={(e) => {
                      const owner = e.target.value
                      act('更新佩戴关系', async () =>
                        setEdit(
                          await api('disc_equip', { id: edit.id, owner }),
                        ),
                      )
                    }}
                  />
                </Field>
                {edit.unverified && (
                  <button
                    disabled={!!busy}
                    onClick={() =>
                      act('确认未装备', async () =>
                        setEdit(
                          await api('disc_equip', { id: edit.id, owner: '' }),
                        ),
                      )
                    }
                  >
                    确认空闲
                  </button>
                )}
                <button
                  className="danger"
                  disabled={!!busy}
                  onClick={() => {
                    if (window.confirm('删除这张库存盘及其佩戴关系？'))
                      act('删除驱动盘', async () => {
                        await api('disc_delete', { id: edit.id })
                        setEdit(null)
                        notify('已删除该盘')
                      })
                  }}
                >
                  删除当前盘
                </button>
              </div>
            </div>
          )}
          <DiscForm
            key={edit.id || 'new'}
            {...props}
            initial={edit}
            onDone={() => setEdit(null)}
          />
        </Panel>
      )}
      <DiscLibrary {...props} onManage={show} />
    </>
  )
}

export function AgentEditor({ initial, ws, act, busy, onDone }) {
  const [name, setName] = useState(initial.name || ''),
    [rank, setRank] = useState(initial.rank || 0),
    [engine, setEngine] = useState(initial.engine || ''),
    [engineRank, setEngineRank] = useState(initial.engineRank || 1),
    [base, setBase] = useState(
      initial.base ? JSON.stringify(initial.base, null, 2) : '',
    ),
    [element, setElement] = useState(initial.element || ''),
    [specialty, setSpecialty] = useState(initial.specialty || '')
  return (
    <form
      onSubmit={(e) => {
        e.preventDefault()
        act('保存代理人', async () => {
          await api('agent_save', {
            name,
            rank: Number(rank),
            level: initial.level || 0,
            engine,
            engineRank: Number(engineRank),
            element,
            specialty,
            base: base.trim() ? readObject(base) : null,
          })
          onDone(name)
        })
      }}
    >
      <div className="form-grid">
        <SearchField label="代理人" required readOnly={!!initial.name} options={ws.agentNames} value={name} onChange={setName} />
        <Field title="影画">
          <Select
            items={[0, 1, 2, 3, 4, 5, 6]}
            value={rank}
            onChange={(e) => setRank(e.target.value)}
          />
        </Field>
        <SearchField label="音擎" options={ws.engineNames} value={engine} onChange={setEngine} />
        <Field title="音擎星级">
          <Select
            items={[1, 2, 3, 4, 5]}
            value={engineRank}
            onChange={(e) => setEngineRank(e.target.value)}
          />
        </Field>
        <Field title="属性">
          <Select
            items={Object.entries({
              ice: '冰',
              fire: '火',
              electric: '电',
              ether: '以太',
              physical: '物理',
              wind: '风',
            })}
            blank="使用目录"
            value={element}
            onChange={(e) => setElement(e.target.value)}
          />
        </Field>
        <Field title="特性">
          <Select
            items={Object.entries({
              attack: '强攻',
              anomaly: '异常',
              rupture: '命破',
              stun: '击破',
              support: '支援',
              defense: '防护',
            })}
            blank="使用目录"
            value={specialty}
            onChange={(e) => setSpecialty(e.target.value)}
          />
        </Field>
      </div>
      <details>
        <summary>自定义基础面板</summary>
        <p className="hint">
          填写裸装数据，例如{' '}
          {'{ "attack": 805, "critical_rate": 0.05, "critical_damage": 0.5 }'}
          。留空时使用战绩或角色目录。
        </p>
        <JsonEditor value={base} onChange={setBase} />
      </details>
      <button className="primary" disabled={busy}>
        保存代理人
      </button>
    </form>
  )
}
