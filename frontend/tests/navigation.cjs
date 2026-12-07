const assert = require('node:assert/strict')
const { chromium } = require(process.env.PLAYWRIGHT_MODULE || 'playwright')

async function checkBounds(nav) {
  const layout = await nav.evaluate(element => {
    const bounds = element.getBoundingClientRect()
    const buttons = [...element.querySelectorAll('button')]
    const clipped = buttons.filter(button => {
      const r = button.getBoundingClientRect()
      const hit = document.elementFromPoint(r.x + r.width / 2, r.y + r.height / 2)
      return !button.contains(hit) || r.left < bounds.left - 1 || r.right > bounds.right + 1 ||
        r.top < bounds.top - 1 || r.bottom > bounds.bottom + 1
    })
    return {
      overflow: [element.scrollWidth - element.clientWidth, element.scrollHeight - element.clientHeight],
      scrollbars: [element.offsetWidth - element.clientWidth, element.offsetHeight - element.clientHeight],
      clipped: clipped.map(button => button.textContent),
      size: [bounds.width, bounds.height],
    }
  })
  assert.deepEqual(layout.overflow, [0, 0], '导航内容越界')
  assert.deepEqual(layout.scrollbars, [0, 0], '导航出现滚动条')
  assert.deepEqual(layout.clipped, [], '有入口无法直接点击')
  return layout.size
}

async function main() {
  const origin = process.argv[2] || 'http://127.0.0.1:34119'
  const browser = await chromium.launch({
    executablePath: process.env.CHROME_PATH,
    ignoreDefaultArgs: ['--hide-scrollbars'],
    args: ['--disable-features=OverlayScrollbar,FluentOverlayScrollbar'],
  })
  try {
    const page = await browser.newPage({ locale: 'zh-CN' })
    await page.goto(new URL('/#models', origin).href)
    const nav = page.getByRole('navigation')
    const agents = nav.getByRole('button', { name: '代理人', exact: true })
    await page.getByText('本地服务已连接').waitFor({ state: 'attached' })
    for (const [width, fontSize] of [[1920, 15], [1536, 15], [1280, 15], [1024, 15],
      [768, 15], [680, 15], [390, 15], [320, 15], [1024, 18], [320, 18]]) {
      await page.setViewportSize({ width, height: 860 })
      await page.evaluate(size => { document.documentElement.style.fontSize = size + 'px' }, fontSize)
      await agents.hover()
      const before = await checkBounds(nav)
      await page.mouse.down()
      await agents.evaluate(async button => {
        await new Promise(requestAnimationFrame)
        await Promise.all(button.getAnimations().map(animation => animation.finished))
      })
      assert.deepEqual(await checkBounds(nav), before, '按住按钮时导航尺寸发生变化')
      await page.mouse.up()
      await page.waitForURL('**/#agents')
      assert.equal(await agents.getAttribute('aria-current'), 'page')
      await checkBounds(nav)

      const buttons = nav.getByRole('button')
      await buttons.first().focus()
      for (let i = 1; i < await buttons.count(); i++) {
        await page.keyboard.press('Tab')
        assert.ok(await buttons.nth(i).evaluate(b => b.matches(':focus-visible')), '键盘焦点丢失')
      }
      await checkBounds(nav)
    }
    console.log('导航按压、松开、页面切换与键盘焦点通过，320–1920px，15px / 18px 字号。')
  } finally {
    await browser.close()
  }
}
main().catch(error => { console.error(error); process.exitCode = 1 })
