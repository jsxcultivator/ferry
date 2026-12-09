import * as ContextMenuPrimitive from '@radix-ui/react-context-menu'
import { cn } from '@/lib/utils'

export const ContextMenu = ContextMenuPrimitive.Root
export const ContextMenuTrigger = ContextMenuPrimitive.Trigger
export const ContextMenuSeparator = () => <ContextMenuPrimitive.Separator className="my-1 h-px bg-rule" />
export const ContextMenuSub = ContextMenuPrimitive.Sub
export const ContextMenuSubTrigger = ({ children }: { children: React.ReactNode }) => (
  <ContextMenuPrimitive.SubTrigger className="flex cursor-pointer select-none items-center justify-between gap-2 rounded px-2 py-1.5 text-[13px] text-ink outline-none data-[highlighted]:bg-well data-[state=open]:bg-well">
    {children}
  </ContextMenuPrimitive.SubTrigger>
)

export function ContextMenuContent({ children }: { children: React.ReactNode }) {
  return (
    <ContextMenuPrimitive.Portal>
      <ContextMenuPrimitive.Content
        className={cn(
          'z-50 min-w-[200px] rounded-md border border-rule bg-paper p-1 shadow-[var(--shadow-float)] ferry-pop',
        )}
      >
        {children}
      </ContextMenuPrimitive.Content>
    </ContextMenuPrimitive.Portal>
  )
}
export function ContextMenuSubContent({ children }: { children: React.ReactNode }) {
  return (
    <ContextMenuPrimitive.Portal>
      <ContextMenuPrimitive.SubContent
        className="z-50 min-w-[180px] rounded-md border border-rule bg-paper p-1 shadow-[var(--shadow-float)] ferry-pop"
      >
        {children}
      </ContextMenuPrimitive.SubContent>
    </ContextMenuPrimitive.Portal>
  )
}

export function ContextMenuItem({
  children,
  danger,
  ...props
}: React.ComponentProps<typeof ContextMenuPrimitive.Item> & { danger?: boolean }) {
  return (
    <ContextMenuPrimitive.Item
      className={cn(
        'flex cursor-pointer select-none items-center justify-between gap-2 rounded px-2 py-1.5 text-[13px] outline-none',
        'data-[highlighted]:bg-well',
        danger ? 'text-danger' : 'text-ink',
      )}
      {...props}
    >
      {children}
    </ContextMenuPrimitive.Item>
  )
}
