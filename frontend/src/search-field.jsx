import React, { useEffect, useId, useRef, useState } from 'react'
import { createPortal } from 'react-dom'
import { autoUpdate, flip, hide, offset, size, useFloating } from '@floating-ui/react-dom'

const menuMiddleware = [
  offset(4),
  flip({ padding: 6, crossAxis: false }),
  size({
    padding: 6,
    apply({ rects, availableHeight, elements }) {
      elements.floating.style.width = rects.reference.width + 'px'
      elements.floating.style.maxHeight = 'min(18rem, ' + Math.max(0, availableHeight) + 'px)'
    },
  }),
  hide(),
]

// Free-text fields keep custom entries. Roster selectors commit a known name
// (or its alias) and restore the selected agent when a partial search loses focus.
export function SearchField({ label, options, value, onChange, restrict = false, emptyLabel, readOnly, ...inputProps }) {
  const id = useId()
  const listId = id + '-list'
  const [open, setOpen] = useState(false)
  const [draft, setDraft] = useState(null)
  const [active, setActive] = useState(-1)
  const composing = useRef(false)
  const { refs, floatingStyles, isPositioned, middlewareData } = useFloating({
    open,
    placement: 'bottom-start',
    strategy: 'fixed',
    middleware: menuMiddleware,
    whileElementsMounted: autoUpdate,
  })
  const items = options.map((o) => typeof o === 'string' ? {value:o} : o)
  if (emptyLabel) items.unshift({value:'', label:emptyLabel})
  const query = (draft || '').trim().toLowerCase()
  const matches = query
    ? items.filter((o) => [o.value, o.alias, o.label].some((s) => s?.toLowerCase().includes(query)))
    : items

  function close() {
    setOpen(false)
    setDraft(null)
    setActive(-1)
  }
  function choose(item) {
    onChange(item.value)
    close()
  }
  function commitText(text) {
    if (!restrict) {
      onChange(text)
    } else {
      const match = items.find((o) => o.value === text || o.alias === text)
      if (match) onChange(match.value)
    }
  }
  function keyDown(event) {
    if (readOnly || composing.current || event.nativeEvent.isComposing || event.keyCode === 229) return
    if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
      event.preventDefault()
      setOpen(true)
      const last = matches.length - 1
      if (event.key === 'ArrowDown') setActive(Math.min(active + 1, last))
      else setActive(active < 0 ? last : Math.max(active - 1, 0))
    } else if (open && event.key === 'Enter') {
      const match = matches[active] || matches.find((o) => o.value === draft || o.alias === draft)
      if (match || restrict) event.preventDefault()
      if (match) choose(match)
      else close()
    } else if (open && event.key === 'Escape') {
      event.preventDefault()
      event.stopPropagation()
      close()
    }
  }
  useEffect(() => {
    if (open && active >= 0) refs.floating.current?.children[active]?.scrollIntoView({block:'nearest'})
  }, [open, active, refs.floating])

  const menu = open && !readOnly && <div id={listId} ref={refs.setFloating} className="suggestions" role="listbox" aria-label={label}
    style={{...floatingStyles, visibility: !isPositioned || middlewareData.hide?.referenceHidden ? 'hidden' : undefined}}
    onMouseDown={(e) => e.preventDefault()}>
    {matches.map((item, i) => <div key={item.value} role="option" id={listId+'-'+i} aria-selected={item.value === value}
      data-active={active === i} onClick={() => choose(item)}>
      <span>{item.label || item.value}</span>{item.alias && item.alias !== item.value && <small>{item.alias}</small>}
    </div>)}
    {!matches.length && <div className="suggestions-empty" role="presentation">没有匹配项</div>}
  </div>
  return <div className="field search-field">
    <label htmlFor={id}>{label}</label>
    <div className="search-control">
      <input {...inputProps} id={id} ref={refs.setReference} readOnly={readOnly} autoComplete="off"
        role={readOnly ? undefined : 'combobox'} aria-autocomplete={readOnly ? undefined : 'list'}
        aria-expanded={readOnly ? undefined : open} aria-controls={open ? listId : undefined}
        aria-activedescendant={open && matches[active] ? listId+'-'+active : undefined}
        value={draft ?? (restrict && value && items.find((item) => item.value === value)?.label || value)}
        onFocus={(e) => {
          if (readOnly) return
          setOpen(true)
          if (restrict) e.target.select()
        }}
        onClick={() => { if (!readOnly) setOpen(true) }}
        onBlur={() => { composing.current = false; close() }}
        onKeyDown={keyDown}
        onCompositionStart={() => { composing.current = true }}
        onCompositionEnd={(e) => { composing.current = false; if (restrict) commitText(e.currentTarget.value) }}
        onChange={(e) => {
          const text = e.currentTarget.value
          setDraft(text)
          setActive(-1)
          setOpen(true)
          if (!restrict || !composing.current && !e.nativeEvent.isComposing) commitText(text)
        }} />
      {!readOnly && <button type="button" tabIndex={-1} className="suggest-toggle" aria-label={(open ? '收起' : '展开')+label}
        onMouseDown={(e) => e.preventDefault()} onClick={() => {
          refs.reference.current?.focus({preventScroll:true})
          if (open) close()
          else setOpen(true)
        }}><span aria-hidden="true" /></button>}
    </div>
    {menu && createPortal(menu, refs.reference.current?.closest('dialog[open]') || document.body)}
  </div>
}
