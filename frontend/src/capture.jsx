import React, { useEffect, useRef, useState } from 'react'
import { api, Field, Panel, Select, Original, discName } from './shared'
import { DiscForm } from './inventory'

function fileData(file) {
  return new Promise((resolve, reject) => {
    const r = new FileReader()
    r.onload = () => resolve(String(r.result).split(',')[1])
    r.onerror = () => reject(Error('图片读取失败'))
    r.readAsDataURL(file)
  })
}
export function Capture(props) {
  const { ws, act, busy, notify } = props
  const [windowInfo, setWindowInfo] = useState(null),
    [scan, setScan] = useState(null),
    [frame, setFrame] = useState(''),
    [owner, setOwner] = useState(''),
    [interval, setIntervalValue] = useState(4),
    [batch, setBatch] = useState([]),
    [drag, setDrag] = useState(false),
    [navMode, setNavMode] = useState(false)
  const [scopeSets, setScopeSets] = useState([])
  const [slot, setSlot] = useState(''),
    [first, setFirst] = useState('1'),
    [last, setLast] = useState('')
  const [inputMode, setInputMode] = useState('foreground')
  const [allPages, setAllPages] = useState(false)
  const [rangeResult, setRangeResult] = useState(null)
  const currentSets = [
    ...new Set(
      ws.discs.filter((d) => d.owner === props.agent).map((d) => d.set),
    ),
  ]
  const file = useRef(null),
    preview = useRef(null)
  async function scanOne(data) {
    const r = await api('disc_scan', {
      ...data,
      owner: owner === '@free' ? '' : owner,
      unequipped: owner === '@free',
    })
    setScan(r)
    setFrame(r.image)
    if (r.status === 'skipped') notify(r.reason)
    return r
  }
  async function upload(files) {
    const images = Array.from(files).filter((f) =>
      ['image/jpeg', 'image/png'].includes(f.type),
    )
    if (!images.length) {
      notify('请选择 PNG 或 JPEG 图片')
      return
    }
    await act('识别 ' + images.length + ' 张截图', async () => {
      const results = []
      for (const f of images) {
        try {
          if (f.size > 12 * 1024 * 1024) throw Error('超过 12 MiB')
          const r = await scanOne({ data: await fileData(f) })
          results.push({
            name: f.name,
            status: r.status === 'saved' ? '已入库' : r.status === 'skipped' ? r.reason : '待复核',
            id: r.image,
          })
        } catch (e) {
          results.push({ name: f.name, status: e.message })
        }
        setBatch([...results])
      }
    })
  }
  useEffect(() => {
    const paste = (e) => {
      if (e.clipboardData.files.length) {
        e.preventDefault()
        upload(e.clipboardData.files)
      }
    }
    document.addEventListener('paste', paste)
    return () => document.removeEventListener('paste', paste)
  }, [owner, busy])
  async function navigate(key, x, y) {
    await act('操作游戏窗口', async () => {
      await api('game_action', { key, x, y, mode: inputMode })
      await new Promise((done) => setTimeout(done, 400))
      const img = await api('game_capture')
      setFrame(img.id)
      setScan(null)
    })
  }
  async function readReview(id) {
    await act('读取识别结果', async () => {
      setScan(await api('review_read', { id }))
      setFrame(id)
    })
  }
  useEffect(() => {
    if (!/^[a-f0-9]{64}$/.test(props.item || '')) return
    const ctl = new AbortController()
    api('review_read', { id: props.item }, ctl.signal).then((r) => {
      setScan(r)
      setFrame(props.item)
    }).catch((e) => { if (e.name !== 'AbortError') notify(e.message) })
    return () => ctl.abort()
  }, [props.item])
  return (
    <>
      <div className="page-title">
        <h1>截图采集</h1>
        <button
          onClick={() =>
            act('检测窗口', async () => setWindowInfo(await api('game_detect')))
          }
        >
          检测游戏窗口
        </button>
      </div>
      <Panel title="按游戏筛选采集">
        <p className="hint">
          在游戏内选好槽位和套装。程序先读取卡片等级，只打开 15 级盘。序号从当前屏左上角开始，按行排列。
        </p>
        <div className="actions">
          <Select
            aria-label="添加采集套装"
            blank="添加目标套装"
            value=""
            items={ws.sets.filter((n) => !scopeSets.includes(n))}
            onChange={(e) => setScopeSets((v) => [...v, e.target.value])}
          />
          {currentSets.length > 0 && (
            <button onClick={() => setScopeSets(currentSets)}>
              使用{props.agent}的套装
            </button>
          )}
          {scopeSets.map((s) => (
            <button
              key={s}
              title={'移除' + s}
              onClick={() => setScopeSets((v) => v.filter((n) => n !== s))}
            >
              {s} ×
            </button>
          ))}
        </div>
        <div className="form-grid">
          <Field title="预期槽位">
            <Select
              blank="全部槽位"
              items={[1, 2, 3, 4, 5, 6]}
              value={slot}
              onChange={(e) => setSlot(e.target.value)}
            />
          </Field>
          <Field title="起始序号">
            <input
              type="number"
              min="1"
              max={allPages ? undefined : 24}
              value={first}
              onChange={(e) => setFirst(e.target.value)}
            />
          </Field>
          <Field title="结束序号">
            <input
              type="number"
              min={Number(first) || 1}
              max={allPages ? undefined : 24}
              placeholder={allPages ? '筛选结果最后一张' : '当前屏最后一张'}
              value={last}
              onChange={(e) => setLast(e.target.value)}
            />
          </Field>
          <Field title="游戏窗口输入">
            <Select
              value={inputMode}
              onChange={(e) => setInputMode(e.target.value)}
              items={[
                ['background', '后台窗口消息'],
                ['foreground', '聚焦游戏后点击'],
              ]}
            />
          </Field>
        </div>
        <label className="check">
          <input
            type="checkbox"
            checked={allPages}
            onChange={(e) => setAllPages(e.target.checked)}
          />
          自动翻页至结束序号或筛选列表末尾
        </label>
        <button
          className="primary"
          disabled={busy || !scopeSets.length}
          onClick={() =>
            act('按范围采集驱动盘', async () => {
              const r = await api('disc_scan_range', {
                sets: scopeSets,
                slot: Number(slot),
                first: Number(first),
                last: Number(last),
                allPages,
                mode: inputMode,
              })
              setRangeResult(r)
            })
          }
        >
          {busy === '按范围采集驱动盘' ? '正在逐张采集…' : '采集当前筛选范围'}
        </button>
        {rangeResult && (
          <>
            <p role="status">
              已查看 {rangeResult.pages || 1} 屏，共 {rangeResult.available} 张
              · 已读取 15 级盘详情 {rangeResult.opened} 张 · 已入库或匹配{' '}
              {rangeResult.items.filter((v) => v.status === 'saved').length} 张
            </p>
            {rangeResult.stopped && <p role="alert">{rangeResult.stopped}</p>}
            <div className="review-list">
              {rangeResult.items.map((v) => (
                <button
                  key={v.index}
                  disabled={!v.image}
                  onClick={() => readReview(v.image)}
                >
                  <span>
                    {v.index} · {v.disc ? discName(v.disc) : '未识别'}
                  </span>
                  <b>
                    {v.reason || (v.status === 'saved' ? '已入库' : '待复核')}
                  </b>
                </button>
              ))}
            </div>
          </>
        )}
      </Panel>
      <div className="columns">
        <Panel
          title="游戏窗口"
          side={
            <small>
              {windowInfo?.running
                ? windowInfo.width + ' × ' + windowInfo.height
                : windowInfo
                  ? '未检测到游戏'
                  : '尚未检测'}
            </small>
          }
        >
          <p className="hint">
            打开驱动盘详情后，单次识别或开启连续采集。待复核的截图也会出现在
            Agent 的工作区。
          </p>
          <div className="actions">
            <button
              className="primary"
              disabled={busy}
              onClick={() => act('截取并识别', () => scanOne({}))}
            >
              截取并识别
            </button>
            <button
              disabled={busy}
              onClick={() =>
                act('抓取窗口', async () => {
                  const r = await api('game_capture')
                  setFrame(r.id)
                  setScan(null)
                })
              }
            >
              仅截图
            </button>
          </div>
          <div className="form-grid two">
            <Field title="采集间隔（秒）">
              <input
                type="number"
                min="2"
                max="60"
                value={interval}
                onChange={(e) => setIntervalValue(e.target.value)}
              />
            </Field>
            <Field title="连续采集">
              <button
                disabled={busy}
                onClick={() =>
                  act('更新采集状态', () =>
                    api('watch_set', {
                      enabled: !ws.watch.active,
                      interval: Number(interval),
                    }),
                  )
                }
              >
                {ws.watch.active ? '停止采集' : '开始采集'}
              </button>
            </Field>
          </div>
          {ws.watch.active && (
            <p className="hint" role="status">
              采集中 · 已识别 {ws.watch.count} 次 ·{' '}
              {ws.watch.last || '等待画面'}
            </p>
          )}
        </Panel>
        <Panel title="导入图片">
          <button
            className={'drop ' + (drag ? 'drag' : '')}
            onClick={() => file.current.click()}
            onDragOver={(e) => {
              e.preventDefault()
              setDrag(true)
            }}
            onDragLeave={() => setDrag(false)}
            onDrop={(e) => {
              e.preventDefault()
              setDrag(false)
              upload(e.dataTransfer.files)
            }}
          >
            <b>＋</b>选择或拖入游戏截图
            <small>PNG / JPEG · 支持多选、Ctrl+V</small>
          </button>
          <input
            ref={file}
            type="file"
            accept="image/png,image/jpeg"
            multiple
            hidden
            onChange={(e) => {
              upload(e.target.files)
              e.target.value = ''
            }}
          />
          <Field title="单次导入的已知佩戴者">
            <Select
              items={[
                ['@free', '确认所选盘均未装备'],
                ...ws.agents.map((a) => [a.name, a.name]),
              ]}
              blank="自动判断 / 匹配库存"
              value={owner}
              onChange={(e) => setOwner(e.target.value)}
            />
          </Field>
        </Panel>
      </div>
      {batch.length > 0 && (
        <Panel title="本批识别">
          <div className="review-list">
            {batch.map((r, i) => (
              <button key={i} disabled={!r.id} onClick={() => readReview(r.id)}>
                <span>{r.name}</span>
                <b>{r.status}</b>
              </button>
            ))}
          </div>
        </Panel>
      )}
      {frame && (
        <Panel
          title={
            scan
              ? scan.status === 'saved'
                ? '已入库 · ' + discName(scan.disc)
                : '复核驱动盘'
              : '游戏截图'
          }
          side={
            <button
              onClick={() => {
                setFrame('')
                setScan(null)
              }}
            >
              关闭
            </button>
          }
        >
          <div ref={preview}>
            <Original
              id={frame}
              onPoint={
                navMode && !scan ? (x, y) => navigate('click', x, y) : undefined
              }
            />
          </div>
          {scan ? (
            <>
              <p className="hint">
                {scan.reason || '已保存识别结果'} · 最低置信度{' '}
                {Math.round(scan.confidence * 100)}%
              </p>
              <details>
                <summary>查看 OCR 原文</summary>
                <pre>{scan.text}</pre>
              </details>
              {scan.status !== 'saved' && (
                <DiscForm
                  key={frame}
                  {...props}
                  initial={{ ...scan.disc, image: frame }}
                  reviewImage={frame}
                  onDone={() => {
                    setScan(null)
                    setFrame('')
                  }}
                />
              )}
            </>
          ) : (
            <div className="actions">
              <button
                className="primary"
                onClick={() => act('识别截图', () => scanOne({ image: frame }))}
              >
                识别这张截图
              </button>
              <label className="check">
                <input
                  type="checkbox"
                  checked={navMode}
                  onChange={(e) => setNavMode(e.target.checked)}
                />
                点击截图操作游戏
              </label>
              {[
                ['left', '←'],
                ['up', '↑'],
                ['down', '↓'],
                ['right', '→'],
                ['enter', '确认'],
                ['escape', '返回'],
              ].map(([key, name]) => (
                <button key={key} disabled={busy} onClick={() => navigate(key)}>
                  {name}
                </button>
              ))}
            </div>
          )}
        </Panel>
      )}
      <Panel title="待复核" side={<small>{ws.reviews.length} 张</small>}>
        {ws.reviews.length ? (
          <div className="review-list">
            {ws.reviews.map((r) => (
              <button key={r.image} onClick={() => readReview(r.image)}>
                <span>{r.reason}</span>
                <small>{r.image.slice(0, 8)}　→</small>
              </button>
            ))}
          </div>
        ) : (
          <p className="empty">目前没有需要复核的截图。</p>
        )}
      </Panel>
    </>
  )
}
