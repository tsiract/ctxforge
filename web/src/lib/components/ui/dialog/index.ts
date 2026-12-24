// shadcn-svelte `dialog` barrel. `Root`/`Trigger`/`Close`/`Title`/`Description`
// are bits-ui primitives; `Content` adds the overlay, panel styling and a
// close button. Dialog is the project's modal primitive.
import { Dialog as DialogPrimitive } from 'bits-ui'
import Content from './dialog-content.svelte'

const Root = DialogPrimitive.Root
const Trigger = DialogPrimitive.Trigger
const Close = DialogPrimitive.Close
const Title = DialogPrimitive.Title
const Description = DialogPrimitive.Description
const Portal = DialogPrimitive.Portal
const Overlay = DialogPrimitive.Overlay

export {
  Root,
  Trigger,
  Close,
  Title,
  Description,
  Content,
  Portal,
  Overlay,
  Root as Dialog,
  Trigger as DialogTrigger,
  Close as DialogClose,
  Title as DialogTitle,
  Description as DialogDescription,
  Content as DialogContent,
  Portal as DialogPortal,
  Overlay as DialogOverlay
}
