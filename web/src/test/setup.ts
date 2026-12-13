import '@testing-library/jest-dom/vitest'

// jsdom does not implement matchMedia; stub it so theme.svelte.ts works.
// Object.defineProperty is used so the partial stub does not need a type
// assertion to satisfy the full MediaQueryList shape.
if (!window.matchMedia) {
  Object.defineProperty(window, 'matchMedia', {
    writable: true,
    value: (query: string) => ({
      matches: false,
      media: query,
      onchange: null,
      addEventListener: () => {},
      removeEventListener: () => {},
      addListener: () => {},
      removeListener: () => {},
      dispatchEvent: () => false
    })
  })
}

// jsdom does not implement startViewTransition; stub it so router works.
if (!document.startViewTransition) {
  Object.defineProperty(document, 'startViewTransition', {
    writable: true,
    value: (cb: () => void) => {
      if (typeof cb === 'function') cb()
      return { finished: Promise.resolve() }
    }
  })
}
