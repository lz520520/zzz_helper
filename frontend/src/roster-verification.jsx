import React, { useEffect, useRef, useState } from 'react'

const officialRecord =
  'https://act.mihoyo.com/app/mihoyo-zzz-game-record/m.html#/zzz/landing'

export function RosterVerification({ action, busy, submit, renew }) {
  const frame = useRef(null)
  const [open, setOpen] = useState(false)
  const [error, setError] = useState('')
  useEffect(() => {
    function receive(event) {
      if (
        !open ||
        event.origin !== 'null' ||
        event.source !== frame.current?.contentWindow
      )
        return
      const msg = event.data
      if (msg?.id !== action.id || msg?.type !== 'zzz-record-result') return
      setOpen(false)
      if (msg.proof) {
        submit({ id: action.id, ...msg.proof })
      } else if (msg.error) {
        setError('验证组件未能加载。请检查网络，或重新获取验证。')
      }
    }
    window.addEventListener('message', receive)
    return () => window.removeEventListener('message', receive)
  }, [action.id, open, submit])

  return (
    <div className="record-check" role="status">
      <strong>
        {action.stage} · 米游社返回 {action.code}
      </strong>
      <p>{action.message}</p>
      <div className="actions">
        {action.kind === 'captcha' && (
          <>
            <button
              className="primary"
              disabled={busy || open}
              onClick={() => {
                setError('')
                setOpen(true)
              }}
            >
              开始本人验证
            </button>
            <button disabled={busy} onClick={renew}>
              重新获取验证
            </button>
          </>
        )}
        <a href={officialRecord} target="_blank" rel="noreferrer">
          打开米游社官方战绩 ↗
        </a>
      </div>
      {error && <p role="alert">{error}</p>}
      {open && (
        <div
          className="record-overlay"
          role="dialog"
          aria-modal="true"
          aria-label="米游社本人验证"
        >
          <div className="record-dialog">
            <div className="actions">
              <strong>米游社本人验证</strong>
              <button onClick={() => setOpen(false)}>关闭</button>
            </div>
            <iframe
              title="极验官方验证"
              sandbox="allow-scripts"
              referrerPolicy="no-referrer"
              ref={frame}
              src="/roster-verify.html"
              onLoad={() =>
                frame.current?.contentWindow?.postMessage(
                  {
                    type: 'zzz-record-init',
                    id: action.id,
                    captchaId: action.captchaId,
                    riskType: action.riskType,
                  },
                  '*',
                )
              }
            />
          </div>
        </div>
      )}
    </div>
  )
}
