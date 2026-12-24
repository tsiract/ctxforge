// shadcn-svelte `tooltip` barrel. Thin wrappers over bits-ui's Tooltip
// primitive; only `Content` carries styling. `Tooltip.Provider` is exported
// because bits-ui requires a provider context to exist above `Root`.
import { Tooltip as TooltipPrimitive } from 'bits-ui'
import Content from './tooltip-content.svelte'

const Root = TooltipPrimitive.Root
const Trigger = TooltipPrimitive.Trigger
const Provider = TooltipPrimitive.Provider
const Portal = TooltipPrimitive.Portal

export {
  Root,
  Trigger,
  Content,
  Provider,
  Portal,
  Root as Tooltip,
  Trigger as TooltipTrigger,
  Content as TooltipContent,
  Provider as TooltipProvider,
  Portal as TooltipPortal
}
