import * as DialogPrimitive from '@radix-ui/react-dialog'
import { X } from 'lucide-react'
import { cn } from '@/lib/utils'

export const Dialog = DialogPrimitive.Root
export const DialogTrigger = DialogPrimitive.Trigger

export function DialogContent({
  children,
  className,
  title,
  description,
  showClose = true,
}: {
  children: React.ReactNode
  className?: string
  title: string
  description?: string
  showClose?: boolean
}) {
  return (
    <DialogPrimitive.Portal>
      <DialogPrimitive.Overlay
        className="ferry-overlay fixed inset-0 z-50 bg-black/30"
      />
      <DialogPrimitive.Content
        className={cn(
          'ferry-dialog fixed left-1/2 top-1/2 z-50 w-full max-w-md -translate-x-1/2 -translate-y-1/2 rounded-lg border border-rule bg-paper p-4 shadow-[var(--shadow-float)]',
          className,
        )}
      >
        <DialogPrimitive.Title className="text-[14px] font-semibold text-ink">{title}</DialogPrimitive.Title>
        {description && (
          <DialogPrimitive.Description className="mt-1 text-[12.5px] text-ink-2">{description}</DialogPrimitive.Description>
        )}
        <div className="mt-3">{children}</div>
        {showClose && (
          <DialogPrimitive.Close className="absolute right-3 top-3 text-ink-3 hover:text-ink" aria-label="Close">
            <X size={15} />
          </DialogPrimitive.Close>
        )}
      </DialogPrimitive.Content>
    </DialogPrimitive.Portal>
  )
}
