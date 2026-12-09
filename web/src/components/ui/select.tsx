import * as SelectPrimitive from '@radix-ui/react-select'
import { Check, ChevronDown } from 'lucide-react'
import { cn } from '@/lib/utils'

export const Select = SelectPrimitive.Root
export const SelectValue = SelectPrimitive.Value

export function SelectTrigger({ children, className }: { children: React.ReactNode; className?: string }) {
  return (
    <SelectPrimitive.Trigger
      className={cn(
        'inline-flex h-7 items-center gap-1.5 rounded border border-rule bg-paper px-2 text-[12.5px] text-ink outline-none',
        className,
      )}
    >
      {children}
      <SelectPrimitive.Icon>
        <ChevronDown size={12} className="text-ink-3" />
      </SelectPrimitive.Icon>
    </SelectPrimitive.Trigger>
  )
}

export function SelectContent({ children }: { children: React.ReactNode }) {
  return (
    <SelectPrimitive.Portal>
      <SelectPrimitive.Content
        className="z-50 overflow-hidden rounded-md border border-rule bg-paper shadow-[var(--shadow-float)] ferry-pop"
      >
        <SelectPrimitive.Viewport className="p-1">{children}</SelectPrimitive.Viewport>
      </SelectPrimitive.Content>
    </SelectPrimitive.Portal>
  )
}

export function SelectItem({ children, value }: { children: React.ReactNode; value: string }) {
  return (
    <SelectPrimitive.Item
      value={value}
      className="relative flex cursor-pointer select-none items-center rounded py-1.5 pl-6 pr-2 text-[13px] text-ink outline-none data-[highlighted]:bg-well"
    >
      <SelectPrimitive.ItemIndicator className="absolute left-1.5">
        <Check size={12} />
      </SelectPrimitive.ItemIndicator>
      <SelectPrimitive.ItemText>{children}</SelectPrimitive.ItemText>
    </SelectPrimitive.Item>
  )
}
