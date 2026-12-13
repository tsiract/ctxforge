import '@testing-library/jest-dom/vitest'

// jsdom does not implement matchMedia; stub it so theme.svelte.js works.
if (!window.matchMedia) {
  window.matchMedia = (query) => ({
    matches: false,
    media: query,
    onchange: null,
    addEventListener: () => {},
    removeEventListener: () => {},
    addListener: () => {},
    removeListener: () => {},
    dispatchEvent: () => false
  })
}

// jsdom does not implement startViewTransition; stub it so router works.
if (!document.startViewTransition) {
  document.startViewTransition = (cb) => {
    if (typeof cb === 'function') cb()
    return { finished: Promise.resolve() }
  }
}
