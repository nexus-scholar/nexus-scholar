// Source notes are ordinary HTML at the end of the essay. Enhance only
// unmodified clicks, leaving copied URLs and native new-tab actions intact.
(() => {
  const drawer = document.getElementById('drawer')
  if (!drawer || typeof drawer.showModal !== 'function') return
  const close = drawer.querySelector('button')
  const title = drawer.querySelector('h3')
  const viewport = drawer.querySelector('.drawer-body')
  const content = drawer.querySelector('#evidence')
  let origin
  for (const link of document.querySelectorAll('a[data-source]')) {
    const source = document.getElementById(link.dataset.source)
    if (!source) continue
    link.setAttribute('aria-haspopup', 'dialog')
    link.setAttribute('aria-controls', drawer.id)
    link.addEventListener('click', event => {
      if (event.defaultPrevented || event.button || event.ctrlKey || event.metaKey || event.altKey || event.shiftKey) return
      event.preventDefault()
      origin = link
      drawer.querySelector('.drawer-head span').textContent = source.querySelector('summary span').textContent
      title.replaceChildren(source.querySelector('summary bdi').cloneNode(true))
      content.replaceChildren(source.querySelector('.source-copy').cloneNode(true))
      drawer.showModal()
      document.documentElement.classList.add('source-open')
      viewport.scrollTop = 0
      title.focus({preventScroll:true})
    })
  }
  close.addEventListener('click', () => drawer.close())
  drawer.addEventListener('click', e => {
    if (e.target !== drawer) return
    const box = drawer.getBoundingClientRect()
    if (e.clientX < box.left || e.clientX > box.right || e.clientY < box.top || e.clientY > box.bottom) drawer.close()
  })
  drawer.addEventListener('close', () => {
    document.documentElement.classList.remove('source-open')
    origin?.focus({preventScroll:true})
  })
})()
