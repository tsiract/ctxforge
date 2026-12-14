// shadcn-svelte `tabs` barrel. Styled wrappers over bits-ui's Tabs primitive.
// The tab's selected value is owned by the caller (the Dashboard keeps it in
// the URL query string), so `Root` stays a plain passthrough.
import { Tabs as TabsPrimitive } from 'bits-ui'
import List from './tabs-list.svelte'
import Trigger from './tabs-trigger.svelte'
import Content from './tabs-content.svelte'

const Root = TabsPrimitive.Root

export { Root, List, Trigger, Content, Root as Tabs, List as TabsList, Trigger as TabsTrigger, Content as TabsContent }
