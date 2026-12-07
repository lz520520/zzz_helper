import React, { useEffect, useState } from 'react'
import QRCode from 'qrcode'
import { api } from './shared'
import { RosterVerification } from './roster-verification'

export const syncing = (p) =>
  ['starting', 'account', 'list', 'details', 'saving'].includes(p?.stage)
export function SyncProgress({ state }) {
  if (!state?.stage) return null
  const { stage, total, completed, current, discs, message } = state
  const labels = {
    starting: '正在启动同步',
    account: '读取绑定账号',
    list: '读取代理人名单',
    details: '读取代理人和装备',
    saving: '正在写入本机库存',
    verification: '等待本人验证',
    error: '同步中断',
    done: '战绩已同步',
  }
  return (
    <div
      className={'sync-progress state-' + stage}
      role="status"
      aria-live="polite"
    >
      <div>
        <b>{labels[stage]}</b>
        <span>
          {stage === 'done'
            ? completed + ' 位代理人 · ' + (discs || 0) + ' 张已装备盘'
            : total > 0
              ? completed +
                ' / ' +
                total +
                ' 位' +
                (current ? ' · ' + current : '')
              : ''}
        </span>
      </div>
      {syncing(state) && (
        <progress
          aria-label="已读取的代理人"
          max={total || 1}
          value={total > 0 && stage !== 'saving' ? completed : undefined}
        />
      )}
      {message && ['error', 'verification'].includes(stage) && (
        <small>{message}</small>
      )}
    </div>
  )
}

export function Accounts({ ws, act, busy, notify, progress, refresh }) {
  const { account, profileId } = ws
  const { identity, lastSync } = account
  const [profiles, setProfiles] = useState([])
  const [label, setLabel] = useState('')
  const [adding, setAdding] = useState(false)
  const [qr, setQR] = useState('')
  const [status, setStatus] = useState('')
  const [uid, setUID] = useState('')
  const running = syncing(progress)
  const disabled = !!busy || running
  const active = profiles.find((p) => p.selected)
  const roles = identity?.roles || []
  const syncUID =
    lastSync?.uid || uid || (roles.length === 1 ? roles[0].uid : '')
  useEffect(() => {
    let alive = true
    api('profile_list')
      .then((r) => {
        if (alive) setProfiles(r)
      })
      .catch((e) => {
        if (alive) notify(e.message)
      })
    return () => {
      alive = false
    }
  }, [profileId, notify])
  useEffect(() => {
    if (!account.url) {
      setQR('')
      return
    }
    let alive = true
    QRCode.toDataURL(account.url, { width: 224 }).then((url) => {
      if (alive) setQR(url)
    })
    return () => {
      alive = false
    }
  }, [account.url])
  useEffect(() => {
    if (!qr) return
    let active = true,
      timer
    async function poll() {
      try {
        const r = await api('login_poll')
        if (!active) return
        setStatus(r.status)
        if (r.status === 'Confirmed' || r.status === 'Expired' || !r.url) {
          setQR('')
          notify(
            r.status === 'Confirmed'
              ? '已登录，可读取账号资料或手动同步战绩。'
              : '二维码已结束，请重新获取。',
          )
          await refresh()
          return
        }
      } catch (e) {
        if (!active) return
        notify(e.message)
        await refresh()
      }
      if (active) timer = setTimeout(poll, 2000)
    }
    timer = setTimeout(poll, 1200)
    return () => {
      active = false
      clearTimeout(timer)
    }
  }, [qr, refresh, notify])
  async function sync(options = {}) {
    const r = await api(
      'roster_sync',
      options.proof ? options : { uid: syncUID, ...options },
    )
    if (r.status === 'synced')
      notify(
        '战绩已更新，共 ' +
          r.agents +
          ' 位代理人、' +
          r.discs +
          ' 张已装备盘。',
      )
  }
  return (
    <>
      <div className="page-title">
        <h1>米游社账号</h1>
        <button
          onClick={() => setAdding(!adding)}
          aria-expanded={adding}
          disabled={disabled}
        >
          ＋ 添加账号
        </button>
      </div>
      {adding && (
        <form
          className="account-add panel actions"
          onSubmit={(e) => {
            e.preventDefault()
            act('添加账号', async () => {
              await api('profile_add', { label: label.trim() })
              notify('已创建独立库存，可以扫码登录。')
            })
          }}
        >
          <label>
            本机档案名称
            <input
              required
              maxLength={40}
              value={label}
              placeholder="例如：我的小号"
              onChange={(e) => setLabel(e.target.value)}
            />
          </label>
          <button className="primary" disabled={disabled || !label.trim()}>
            创建并切换
          </button>
          <button type="button" onClick={() => setAdding(false)}>
            取消
          </button>
        </form>
      )}
      <div className="account-layout">
        <section className="panel account-profiles">
          <h2>本机账号</h2>
          {profiles.map((p) => (
            <button
              key={p.id}
              className={'profile-option ' + (p.selected ? 'on' : '')}
              aria-pressed={p.selected}
              disabled={disabled || p.selected}
              onClick={() =>
                act('切换账号', async () => {
                  await api('profile_switch', { id: p.id })
                  notify('已切换账号与库存。')
                })
              }
            >
              <span>{p.label}</span>
              <small>{p.selected ? '当前' : '切换'}</small>
            </button>
          ))}
        </section>
        <div className="account-sections">
          <section className="panel identity-card">
            <div className="account-line">
              <div className="account-label">
                <span aria-hidden="true" className="account-monogram">
                  {(identity?.nickname || active?.label || '米').slice(0, 1)}
                </span>
                <div>
                  <h2>{identity?.nickname || active?.label || '本机账号'}</h2>
                  <small>
                    {identity?.id
                      ? '米游社通行证 ' + identity.id
                      : '米游社通行证'}
                  </small>
                </div>
              </div>
              <span className="login-status">
                {account.connected ? '本机已登录' : '未登录'}
              </span>
            </div>
            {roles.length > 0 && (
              <div className="role-grid">
                {roles.map((r) => (
                  <div key={r.uid}>
                    <strong>{r.nickname || '绝区零角色'}</strong>{' '}
                    <small>
                      Lv.{r.level} · {r.server}
                    </small>
                    <div>UID {r.uid}</div>
                  </div>
                ))}
              </div>
            )}
            {!roles.length && lastSync?.uid && (
              <p className="hint">库存绑定角色 UID {lastSync.uid}</p>
            )}
            <div className="actions">
              <button
                className={account.connected ? 'quiet' : 'primary'}
                disabled={disabled}
                onClick={() =>
                  act('获取登录二维码', async () => {
                    const r = await api('login_start')
                    setStatus(r.status)
                  })
                }
              >
                {account.connected ? '重新扫码' : '扫码登录'}
              </button>
              {account.connected && (
                <button
                  disabled={disabled}
                  onClick={() =>
                    act('读取用户资料', async () => {
                      await api('account_profile')
                      notify('账号资料已更新。')
                    })
                  }
                >
                  更新用户资料
                </button>
              )}
              {(account.connected || account.notice) && (
                <button
                  className="quiet"
                  disabled={disabled}
                  onClick={() =>
                    act('退出本机登录', async () => {
                      await api('login_forget')
                      setQR('')
                      notify('已退出登录，库存已保留。')
                    })
                  }
                >
                  退出登录
                </button>
              )}
            </div>
            {account.notice && <p role="status">{account.notice}</p>}
            {qr && (
              <div className="qr">
                <img src={qr} alt="米游社登录二维码" />
                <span>
                  {status === 'Scanned'
                    ? '已扫码，等待确认'
                    : '请用米游社 App 扫码确认'}
                </span>
              </div>
            )}
          </section>
          <section className="panel sync-panel">
            <div className="account-line">
              <div>
                <h2>战绩同步</h2>
                <span className="hint">
                  从绝区零战绩读取代理人和已装备驱动盘。
                </span>
              </div>
              <button
                className="primary"
                disabled={
                  disabled ||
                  !account.connected ||
                  (!!account.syncAction &&
                    account.syncAction.kind === 'captcha')
                }
                onClick={() => act('同步战绩', () => sync())}
              >
                {running
                  ? '同步中…'
                  : progress?.stage === 'verification' && !account.syncAction
                    ? '重新获取验证'
                    : '刷新战绩'}
              </button>
            </div>
            {!lastSync?.uid && account.connected && (
              <label className="role-select">
                游戏角色
                {roles.length ? (
                  <select
                    value={syncUID}
                    onChange={(e) => setUID(e.target.value)}
                  >
                    <option value="">请选择角色</option>
                    {roles.map((r) => (
                      <option key={r.uid} value={r.uid}>
                        {r.nickname} · {r.uid}
                      </option>
                    ))}
                  </select>
                ) : (
                  <input
                    aria-label="绝区零 UID"
                    value={uid}
                    onChange={(e) => setUID(e.target.value)}
                    placeholder="多个绑定角色时填写 UID"
                  />
                )}
              </label>
            )}
            {lastSync?.updated && (
              <dl className="sync-facts">
                <div>
                  <dt>最近更新</dt>
                  <dd>{new Date(lastSync.updated).toLocaleString('zh-CN')}</dd>
                </div>
                <div>
                  <dt>代理人</dt>
                  <dd>{lastSync.agents} 位</dd>
                </div>
                <div>
                  <dt>已装备盘</dt>
                  <dd>{lastSync.discs} 张</dd>
                </div>
              </dl>
            )}
            <SyncProgress state={progress} />
            {account.syncAction && (
              <RosterVerification
                key={account.syncAction.id || account.syncAction.code}
                action={account.syncAction}
                busy={busy}
                submit={(proof) => act('验证并继续同步', () => sync({ proof }))}
                renew={() => act('重新获取验证', () => sync({ renew: true }))}
              />
            )}
          </section>
        </div>
      </div>
    </>
  )
}
